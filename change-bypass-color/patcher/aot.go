package main

// Patching an ahead-of-time compiled Claude Code (Bun 1.4.6+, Claude Code
// 2.1.339+). Bun compiles the JavaScript to native code and ships no source,
// so the color string itself cannot be rewritten: short strings are packed
// with shared bytes, and "error" is used all over the program. Instead the
// patch changes which string the bypass entry of the mode table loads.
//
// What the compiled mode table looks like (reverse-engineered on 2.1.339, arm64
// macOS and x86-64 Linux; nothing here is documented by Bun):
//
//   - The Bun payload holds a blob starting "BUNAOT01". At blob+0x70 is a
//     table of {u32 offset, u32 size} sections, offsets relative to the blob.
//   - On macOS, Bun splits this up in newer builds (seen in 2.1.355-2.1.358):
//     the blob is in __BUN,__bun_data, with no length word or trailer, and the
//     machine code is in __BUN_CODE,__bun_code. The instructions are the same.
//     Linux builds still have one .bun section holding both.
//   - One section is a string pool (all string bytes, packed, substrings
//     shared). Another is a string table: one u32 per string ID, equal to
//     (offset in pool << 7) | length. Only some IDs have entries there;
//     short strings like "error" are resolved another way, which this
//     patcher never needs.
//   - Code loads a string by its ID into a register and calls a stub that
//     resolves it through a per-process cache. Either the stub stores the
//     string into a slot of the object being built, or it returns it in the
//     same register and the next instruction stores it. The exact
//     instructions per architecture are listed above idLoad below.
//   - Each mode entry loads title, shortTitle, indicator, symbol, color and
//     external in source order. The color is the first ID pair after the
//     indicator's ID pair.
//
// So: find the indicator IDs of the modes, take the ID load after each, check
// the bypass and donor loads store into the same slot, and copy the donor's ID
// into the bypass load's immediate. Same length, nothing else moves.
//
// The compiled code keeps the bypass color in a register that the dontAsk
// entry reuses (both were "error"), so dontAsk changes color too.

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
)

const aotMagic = "BUNAOT01"

// Indicator strings of each mode in Claude Code's mode table.
var modeIndicators = map[string]string{
	"default":     "manual mode",
	"plan":        "plan mode",
	"acceptEdits": "accept edits",
	"auto":        "auto mode",
	"bypass":      "bypass permissions",
}

type section struct{ off, size uint32 }

type aotImage struct {
	blob     []byte // the AOT blob, a sub-slice of the file data
	code     []byte // the machine code: the blob itself, or its own section
	blobFile uint64 // file offset of blob[0]
	sections []section
	arm64    bool // machine code is arm64; otherwise amd64
}

// findAOT returns the AOT blob inside the Bun payload, or nil if the binary
// is not ahead-of-time compiled. code is the machine code's own section, or
// nil when the blob holds it.
func findAOT(data []byte, payload, end uint64, code []byte, arm64 bool) (*aotImage, error) {
	search := end
	if search > payload+(1<<20) {
		search = payload + (1 << 20)
	}
	i := bytes.Index(data[payload:search], []byte(aotMagic))
	if i < 0 {
		return nil, nil
	}
	start := payload + uint64(i)
	blob := data[start:end]
	if code == nil {
		code = blob
	}
	a := &aotImage{blob: blob, code: code, blobFile: start, arm64: arm64}
	if start%4 != 0 {
		return nil, errors.New("AOT blob is not 4-byte aligned: unknown layout")
	}
	// Section table: {u32 off, u32 size} pairs from 0x70 for as long as they
	// make sense.
	for p := 0x70; p+8 <= 0x400 && p+8 <= len(blob); p += 8 {
		off := binary.LittleEndian.Uint32(blob[p:])
		size := binary.LittleEndian.Uint32(blob[p+4:])
		if uint64(off)+uint64(size) > uint64(len(blob)) {
			break
		}
		a.sections = append(a.sections, section{off, size})
	}
	if len(a.sections) < 8 {
		return nil, fmt.Errorf("AOT section table not found (%d entries): unknown layout", len(a.sections))
	}
	return a, nil
}

// sectionOf returns the smallest section holding blob offset p.
func (a *aotImage) sectionOf(p uint32) (section, bool) {
	var best section
	found := false
	for _, s := range a.sections {
		if s.size == 0 || p < s.off || p >= s.off+s.size {
			continue
		}
		if !found || s.size < best.size {
			best, found = s, true
		}
	}
	return best, found
}

// stringIDs returns the candidate IDs of string s: for every place s sits in
// a section, the index of any 4-byte-aligned (offset<<7 | len) entry naming it.
func (a *aotImage) stringIDs(s string) []uint32 {
	if len(s) > 127 {
		return nil
	}
	var ids []uint32
	seen := map[uint32]bool{}
	for from := 0; ; {
		i := bytes.Index(a.blob[from:], []byte(s))
		if i < 0 {
			break
		}
		at := uint32(from + i)
		from += i + 1
		pool, ok := a.sectionOf(at)
		if !ok {
			continue
		}
		var key [4]byte
		binary.LittleEndian.PutUint32(key[:], (at-pool.off)<<7|uint32(len(s)))
		for f := 0; ; {
			j := bytes.Index(a.blob[f:], key[:])
			if j < 0 {
				break
			}
			pos := uint32(f + j)
			f += j + 1
			if pos%4 != 0 {
				continue
			}
			tbl, ok := a.sectionOf(pos)
			if !ok || tbl.off%4 != 0 || tbl == pool {
				continue
			}
			id := (pos - tbl.off) / 4
			if !seen[id] {
				seen[id] = true
				ids = append(ids, id)
			}
		}
	}
	return ids
}

// An ID load is the instruction(s) putting a string ID in a register, which
// the next instruction passes to a stub with a call. Positions are byte
// offsets into the code.
//
//	arm64: movz xR, #lo ; movk xR, #hi, lsl #16 ; bl stub
//	amd64: mov r32, imm32 (b8+r, or 41 b8+r for r8d-r15d) ; call stub (e8)
//
// Then either the stub stores the string into a slot of the object being
// built, or it returns it in the same register and the next instruction
// stores it: arm64 `stur xR, [x0, #slot]`, amd64 `mov [reg+slot], rR`.

type idLoad struct {
	pos, size int    // where the load starts and how long it is, call excluded
	id, reg   uint32 // the ID and the register it goes in
}

func (a *aotImage) step() int {
	if a.arm64 {
		return 4
	}
	return 1
}

func (a *aotImage) loadAt(p int) (idLoad, bool) {
	if a.arm64 {
		return a.loadArm64(p)
	}
	return a.loadAmd64(p)
}

func (a *aotImage) slotOf(l idLoad) (int32, bool) {
	if a.arm64 {
		return a.slotArm64(l)
	}
	return a.slotAmd64(l)
}

func (a *aotImage) setID(l idLoad, id uint32) {
	if a.arm64 {
		w0, w1 := a.u32(l.pos), a.u32(l.pos+4)
		a.putU32(l.pos, w0&^(0xffff<<5)|(id&0xffff)<<5)
		a.putU32(l.pos+4, w1&^(0xffff<<5)|(id>>16)<<5)
		return
	}
	a.putU32(l.pos+l.size-4, id)
}

func (a *aotImage) u32(p int) uint32 { return binary.LittleEndian.Uint32(a.code[p:]) }

func (a *aotImage) putU32(p int, v uint32) { binary.LittleEndian.PutUint32(a.code[p:], v) }

// arm64

func isMovz64(w uint32) bool      { return w&0xffe00000 == 0xd2800000 } // hw=0
func isMovk64Lsl16(w uint32) bool { return w&0xffe00000 == 0xf2a00000 }
func imm16(w uint32) uint32       { return (w >> 5) & 0xffff }
func isBL(w uint32) bool          { return w&0xfc000000 == 0x94000000 }

// blTarget returns the byte offset a `bl` at byte offset p jumps to.
func blTarget(p int, w uint32) int { return p + 4*int(int32(w<<6)>>6) }

// sturX0 reports whether w is `stur xT, [x0, #imm]` and returns T and imm.
func sturX0(w uint32) (t uint32, imm int32, ok bool) {
	if w&0xffe00c00 != 0xf8000000 || (w>>5)&31 != 0 {
		return 0, 0, false
	}
	return w & 31, int32(((w>>12)&0x1ff)<<23) >> 23, true
}

func (a *aotImage) loadArm64(p int) (idLoad, bool) {
	if p < 0 || p%4 != 0 || p+12 > len(a.code) {
		return idLoad{}, false
	}
	w0, w1 := a.u32(p), a.u32(p+4)
	if !isMovz64(w0) || !isMovk64Lsl16(w1) || w0&31 != w1&31 || !isBL(a.u32(p+8)) {
		return idLoad{}, false
	}
	return idLoad{pos: p, size: 8, id: imm16(w0) | imm16(w1)<<16, reg: w0 & 31}, true
}

func (a *aotImage) slotArm64(l idLoad) (int32, bool) {
	call := l.pos + l.size
	if call+8 <= len(a.code) {
		if t, imm, ok := sturX0(a.u32(call + 4)); ok && t == l.reg {
			return imm, true
		}
	}
	stub := blTarget(call, a.u32(call))
	for k := stub; k < stub+32 && k >= 0 && k+4 <= len(a.code); k += 4 {
		if t, imm, ok := sturX0(a.u32(k)); ok && t == 16 {
			return imm, true
		}
	}
	return 0, false
}

// amd64

func (a *aotImage) loadAmd64(p int) (idLoad, bool) {
	b := a.code
	if p < 0 || p+11 > len(b) {
		return idLoad{}, false
	}
	l := idLoad{pos: p, size: 5}
	op := b[p]
	if op == 0x41 {
		l.size, l.reg, op = 6, 8, b[p+1]
	}
	if op < 0xb8 || op > 0xbf || b[p+l.size] != 0xe8 {
		return idLoad{}, false
	}
	l.reg += uint32(op - 0xb8)
	l.id = a.u32(p + l.size - 4)
	return l, true
}

// storeAmd64 reports whether the bytes at p are `mov [base+disp8], reg` with
// a 64-bit register (REX.W 89, mod=01, no SIB), returning reg and disp8.
func (a *aotImage) storeAmd64(p int) (reg uint32, disp int32, ok bool) {
	b := a.code
	if p < 0 || p+4 > len(b) || b[p]&0xf8 != 0x48 || b[p+1] != 0x89 {
		return 0, 0, false
	}
	m := b[p+2]
	if m>>6 != 1 || m&7 == 4 {
		return 0, 0, false
	}
	return uint32(m>>3&7) | uint32(b[p]>>2&1)<<3, int32(int8(b[p+3])), true
}

func (a *aotImage) slotAmd64(l idLoad) (int32, bool) {
	call := l.pos + l.size
	if reg, disp, ok := a.storeAmd64(call + 5); ok && reg == l.reg {
		return disp, true
	}
	stub := call + 5 + int(int32(a.u32(call+1)))
	for k := stub; k < stub+24 && k >= 0 && k < len(a.code); k++ {
		if a.code[k] == 0xc3 {
			break
		}
		if _, disp, ok := a.storeAmd64(k); ok {
			return disp, true
		}
	}
	return 0, false
}

// colorAfter finds, in [from, to), the load of indicator ID ind and returns
// the next ID load after it: the mode's color.
func (a *aotImage) colorAfter(ind uint32, from, to int) (idLoad, bool) {
	for p := from; p < to; p += a.step() {
		l, ok := a.loadAt(p)
		if !ok || l.id != ind {
			continue
		}
		for q := p + l.size + 1; q < p+96 && q < len(a.code); q++ {
			if q%a.step() != 0 {
				continue
			}
			if c, ok := a.loadAt(q); ok {
				return c, true
			}
		}
	}
	return idLoad{}, false
}

type modeTable struct {
	bypassColor idLoad            // the bypass entry's color load
	colors      map[string]idLoad // mode -> its color load
}

// findModeTable locates the compiled mode table: code loading the indicator
// IDs of all five modes close together, whose color loads share one slot.
func (a *aotImage) findModeTable() (*modeTable, error) {
	ids := map[string][]uint32{}
	for mode, s := range modeIndicators {
		ids[mode] = a.stringIDs(s)
		if len(ids[mode]) == 0 {
			return nil, fmt.Errorf("string %q not found in the AOT string table: layout changed", s)
		}
	}
	var found []*modeTable
	const window = 1024 // bytes around the bypass indicator
	for p := 0; p < len(a.code); p += a.step() {
		l, ok := a.loadAt(p)
		if !ok || !contains(ids["bypass"], l.id) {
			continue
		}
		bc, ok := a.colorAfter(l.id, p, p+1)
		if !ok {
			continue
		}
		slot, ok := a.slotOf(bc)
		if !ok {
			continue
		}
		from, to := max(0, p-window), min(len(a.code), p+window)
		t := &modeTable{bypassColor: bc, colors: map[string]idLoad{}}
		for mode := range modeIndicators {
			if mode == "bypass" {
				continue
			}
			for _, mid := range ids[mode] {
				if c, ok := a.colorAfter(mid, from, to); ok {
					if s, ok := a.slotOf(c); ok && s == slot {
						t.colors[mode] = c
						break
					}
				}
			}
		}
		if len(t.colors) == len(modeIndicators)-1 {
			found = append(found, t)
		}
	}
	switch len(found) {
	case 0:
		return nil, errors.New("bypass mode color not found in the compiled mode table: Claude Code's code changed, patch by hand")
	case 1:
		return found[0], nil
	default:
		return nil, fmt.Errorf("compiled mode table found %d times: refusing to guess", len(found))
	}
}

func contains(s []uint32, v uint32) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

// patchAOT points the bypass entry's color at the color of mode `like`.
func patchAOT(a *aotImage, like string, dryRun bool) error {
	t, err := a.findModeTable()
	if err != nil {
		return err
	}
	donor, ok := t.colors[like]
	if !ok {
		return fmt.Errorf("unknown mode %q: use default, plan, acceptEdits or auto", like)
	}
	b := t.bypassColor
	fmt.Printf("AOT mode table: bypass color load at code+0x%x (register %d), string ID 0x%x -> 0x%x (the %s mode's color)\n",
		b.pos, b.reg, b.id, donor.id, like)
	if b.id == donor.id {
		fmt.Println("already patched")
		return nil
	}
	if !dryRun {
		a.setID(b, donor.id)
	}
	return nil
}
