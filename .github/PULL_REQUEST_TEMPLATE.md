### Summary

What changed and why, in a sentence or two.

### Testing

- [ ] Go: `go test -p 1 ./...`
- [ ] Web: `npm run check -w www` and `npm run test -w www`

### Player notes

If players will notice this change, write the line that ships in the patch
notes, in player terms, starting a line here. Indenting and wrapping are
fine: a note runs until a blank line or the next `player:` line. The squash
merge carries the body into the commit message, and tools/changelog.py
reads the note from anywhere in it:

    player: ...

For internal work, leave this section out.
