### Summary

What changed and why, in a sentence or two.

### Player notes

If players will notice this change, write the line that ships in the patch
notes, in player terms, on its own line here. The squash merge carries it
into the commit as the `player:` trailer, and it feeds the /changelog/ page
and the Discord patch notes:

    player: ...

For internal work, leave this section out.

### Testing

- [ ] Go: `go test -p 1 ./...`
- [ ] Web: `npm run check -w www` and `npm run test -w www`
