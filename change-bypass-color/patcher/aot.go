package main

// Patching an ahead-of-time compiled Claude Code (Bun 1.4.6+, Claude Code
// 2.1.339+). Bun compiles the JavaScript to native code and ships no source,
// so the color string itself cannot be rewritten: short strings are packed
// with shared bytes, and "error" is used all over the program. Instead the
// patch changes which string the bypass entry of the mode table loads.
//
// What the compiled mode table looks like (arm64, reverse-engineered on
// 2.1.339, nothing here is documented by Bun):
//
//   - The Bun payload holds a blob starting "BUNAOT01". At blob+0x70 is a
//     table of {u32 offset, u32 size} sections, offsets relative to the blob.
//   - One section is a string pool (all string bytes, packed, substrings
//     shared). Another is a string table: one u32 per string ID, equal to
//     (offset in pool << 7) | length. Only some IDs have entries there;
//     short strings like "error" are resolved another way, which this
//     patcher never needs.
//   - Code loads a string by its ID: `movz xR, #lo; movk xR, #hi, lsl #16`,
//     then `bl` a stub that resolves the ID. Either the stub stores the
//     string into a slot of the object in x0 (`stur x16, [x0, #slot]`), or
//     it returns it in xR and the next instruction stores it
//     (`stur xR, [x0, #slot]`).
//   - Each mode entry loads title, shortTitle, indicator, symbol, color and
//     external in source order. The color is the first ID pair after the
//     indicator's ID pair.
//
// So: find the indicator IDs of the modes, take the ID pair after each, check
// the bypass and donor pairs store into the same slot, and copy the donor's ID
// into the bypass pair's immediates. Same length, nothing else moves.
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
	blobFile uint64 // file offset of blob[0]
	sections []section
	words    int // number of 4-byte words in blob
}

func (a *aotImage) word(i int) uint32 { return binary.LittleEndian.Uint32(a.blob[i*4:]) }

func (a *aotImage) putWord(i int, v uint32) { binary.LittleEndian.PutUint32(a.blob[i*4:], v) }

// findAOT returns the AOT blob inside the Bun payload, or nil if the binary
// is not ahead-of-time compiled.
func findAOT(data []byte, payload, end uint64) (*aotImage, error) {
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
	a := &aotImage{blob: blob, blobFile: start, words: len(blob) / 4}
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

// arm64 decoding, just what the mode table uses.

func isMovz64(w uint32) bool      { return w&0xffe00000 == 0xd2800000 } // hw=0
func isMovk64Lsl16(w uint32) bool { return w&0xffe00000 == 0xf2a00000 }
func imm16(w uint32) uint32       { return (w >> 5) & 0xffff }
func rd(w uint32) uint32          { return w & 31 }
func isBL(w uint32) bool          { return w&0xfc000000 == 0x94000000 }

func blTarget(i int, w uint32) int {
	off := int32(w<<6) >> 6 // sign-extend imm26
	return i + int(off)
}

// sturX0 reports whether w is `stur xT, [x0, #imm]` and returns T and imm.
func sturX0(w uint32) (t uint32, imm int32, ok bool) {
	if w&0xffe00c00 != 0xf8000000 || (w>>5)&31 != 0 {
		return 0, 0, false
	}
	imm = int32((w>>12)&0x1ff<<23) >> 23
	return w & 31, imm, true
}

// idPair reports whether words i, i+1 load a 32-bit ID into one register.
func (a *aotImage) idPair(i int) (id, reg uint32, ok bool) {
	if i < 0 || i+1 >= a.words {
		return 0, 0, false
	}
	w0, w1 := a.word(i), a.word(i+1)
	if !isMovz64(w0) || !isMovk64Lsl16(w1) || rd(w0) != rd(w1) {
		return 0, 0, false
	}
	return imm16(w0) | imm16(w1)<<16, rd(w0), true
}

// slotOf returns the object slot the ID pair at i ends up stored in: through
// the stub it calls, or by the store right after the call.
func (a *aotImage) slotOf(i int) (int32, bool) {
	_, reg, ok := a.idPair(i)
	if !ok || i+3 >= a.words || !isBL(a.word(i+2)) {
		return 0, false
	}
	if t, imm, ok := sturX0(a.word(i + 3)); ok && t == reg {
		return imm, true
	}
	stub := blTarget(i+2, a.word(i+2))
	for k := stub; k < stub+8 && k >= 0 && k < a.words; k++ {
		if t, imm, ok := sturX0(a.word(k)); ok && t == 16 {
			return imm, true
		}
	}
	return 0, false
}

// colorAfter finds, in the window [from, to), the ID pair loading indicator
// ID ind, and returns the index of the next ID pair: the mode's color.
func (a *aotImage) colorAfter(ind uint32, from, to int) (int, bool) {
	for i := from; i < to; i++ {
		if id, _, ok := a.idPair(i); !ok || id != ind {
			continue
		}
		for j := i + 2; j < i+16 && j < a.words; j++ {
			if _, _, ok := a.idPair(j); ok {
				return j, true
			}
		}
	}
	return 0, false
}

type modeTable struct {
	bypassColor int            // word index of the bypass color ID pair
	colors      map[string]int // mode -> word index of its color ID pair
}

// findModeTable locates the compiled mode table: a window of code loading
// the indicator IDs of all five modes, whose color pairs share one slot.
func (a *aotImage) findModeTable() (*modeTable, error) {
	ids := map[string][]uint32{}
	for mode, s := range modeIndicators {
		ids[mode] = a.stringIDs(s)
		if len(ids[mode]) == 0 {
			return nil, fmt.Errorf("string %q not found in the AOT string table: layout changed", s)
		}
	}
	var found []*modeTable
	const window = 256 // words around the bypass indicator
	for i := 0; i+1 < a.words; i++ {
		id, _, ok := a.idPair(i)
		if !ok || !contains(ids["bypass"], id) {
			continue
		}
		from, to := max(0, i-window), min(a.words, i+window)
		bc, ok := a.colorAfter(id, i, i+1)
		if !ok {
			continue
		}
		slot, ok := a.slotOf(bc)
		if !ok {
			continue
		}
		t := &modeTable{bypassColor: bc, colors: map[string]int{}}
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
	newID, _, _ := a.idPair(donor)
	oldID, reg, _ := a.idPair(t.bypassColor)
	fmt.Printf("AOT mode table: bypass color pair at blob+0x%x (x%d), string ID 0x%x -> 0x%x (the %s mode's color)\n",
		t.bypassColor*4, reg, oldID, newID, like)
	if oldID == newID {
		fmt.Println("already patched")
		return nil
	}
	if dryRun {
		return nil
	}
	w0, w1 := a.word(t.bypassColor), a.word(t.bypassColor+1)
	a.putWord(t.bypassColor, w0&^(0xffff<<5)|(newID&0xffff)<<5)
	a.putWord(t.bypassColor+1, w1&^(0xffff<<5)|(newID>>16)<<5)
	return nil
}
