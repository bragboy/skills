---
name: google-review-analysis
description: Read the Google Maps reviews of a place (a visa centre, clinic, hotel, restaurant, office, any business) and turn them into practical, trustworthy guidance for the user's actual visit. Asks which place and what timeline (last year recommended), checks a Google account is logged in first, filters out solicited and fake reviews as noise, and reports the real rules, quirks and gotchas (parking, bags, payment, waiting, staff, hidden charges and whatever matters for the user's situation). Use on /google-review-analysis or when the user asks to read, analyse or summarise Google reviews of a place.
---

# Google review analysis

The goal is not a star average. It is what someone about to visit actually needs to know, judged sceptically, because review pages are full of solicited five-stars.

## 1. Ask first (one round of questions, with the question tool if there is one)

1. **Which place(s).** A Google Maps link is best; a name plus city works (search Maps and confirm the exact listing with the user if there are several). Several places can be compared in one run, for example two branches of the same chain.
2. **Timeline.** Offer: **last 1 year (recommended)**, last 6 months, last 2 years, all time, or a custom date. Old reviews describe rules and staff that may have changed.
3. **Context.** What the user is going there for, when, and with whom (for example "visa appointment Monday 08:30 with a 12-year-old, planning to bring laptops"). Ask for specific worries. Use the answer to decide what to look for (step 4); do not ask a long questionnaire.

## 2. Browser and login

- Use a visible browser the user can watch (Playwright MCP, or whatever browser automation the session's instructions prefer). Never headless.
- Before reading, check that at least one Google account is logged in: open https://accounts.google.com/ and confirm it lands on the account page (myaccount.google.com) rather than a sign-in form. Logged-out Maps pages hide or truncate reviews.
- If not logged in, open the sign-in page and let the user type their own credentials. Never type passwords yourself.
- Read only. Never post, like, report or reply to anything.
- Do not sink time into a tool that misbehaves. If a browser tool fails twice on the same step, switch to another one or report the blocker; the user wants the findings, not a debugging session.

## 3. Collect the reviews

- On the place page open **Reviews**, then **Sort > Newest**.
- The review list is a scrollable panel, not the page. Scroll that element in a loop (set its scrollTop to its scrollHeight, wait about a second) until the last review's relative date passes the chosen timeline ("2 years ago" for a one-year window) or no new reviews load.
- Expand every "More" / "See more" button so long reviews are complete.
- Extract per review, with one script run rather than clicking through: stars (from the aria-label), relative date, full text, owner response if any, and the reviewer's review count or "Local Guide" badge if shown. Keep reviewer names out of the report.
- Keep only reviews inside the timeline. Note the total count per place.
- Large places (hundreds of reviews) are a good job for a subagent; brief it with the place, timeline, context and the rules in this file, and time-box it (about 20 minutes).

## 4. Separate signal from noise

Treat these as **likely solicited or fake** and leave them out of the findings (count them, do not quote them):
- one-liners of pure praise ("very good service", "excellent staff") and star-only reviews with no text
- praise that names a specific counter or front-desk person, especially when the same names recur
- bursts of similar five-stars on the same days or weeks
- reviewers with one review and no photo or badge
- reviews saying staff asked them to review, or offering a reward

Weight heavily: specific, detailed accounts of any rating, with times, amounts, steps or problems that were solved; recent ones over old ones; anything repeated independently by several credible reviewers. A credible four-star with one complaint is worth more than fifty one-line five-stars. Treat owner responses as the business's side, not evidence.

## 5. What to look for

Always check: opening hours versus reality, waiting and queues, how early you can or must arrive, payment methods (cash, card, UPI, change), hidden charges and upselling, staff and security behaviour, and anything people were turned away for.

Then go wider based on the context from step 1. Parking is one example, not the list. Think about what this kind of place and this visit make likely to matter:
- logistics: parking, access, stairs or lifts, entrances, nearby food, toilets, waiting space, heat or rain exposure
- what you may bring: bags, laptops, phones, power banks, food and water, lockers or cloakrooms, nearby places that hold bags
- process quirks: tokens, documents or printouts demanded on the spot, photo rules, who may accompany whom (children, elderly, disabled), language
- outcomes: how long the result or delivery took, follow-up problems, refunds
- anything surprising that several credible reviewers mention, even if nobody asked about it

If the reviews say nothing about one of the user's worries, say so plainly and point to where the real rule lives (official site, appointment letter, a phone call) instead of guessing.

## 6. Report

Plain, short, practical. For each place:
- counts: reviews in the window, star distribution, how many were judged solicited or empty, how many credible
- findings grouped by topic, each with a confidence (high, medium, low or no data) and one or two short quotes with their relative dates
- a short "what to do" list for the user's visit, built from the findings and their context
- when comparing places, the differences that matter

Keep it under about 700 words unless the user asks for more. Never invent a rule the reviews and official sources do not support.
