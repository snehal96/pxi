# Release notes

One file per release, named after its tag: `pxi-v0.3.1.md`. What it says goes at the
top of that release's page on GitHub, and the Mac app shows it in its update prompt.
Write it for people using pxi: what is new and what is fixed, in a few lines.

- **New release:** push the notes file with the release, then push the tag. The
  release workflow (`.github/workflows/pxi-release.yml`) puts the notes first and
  GitHub's "Full Changelog" link after them.
- **Release that is already out:** push a new or changed notes file to `master`.
  `.github/workflows/pxi-release-notes.yml` writes it to that release's page.

Both workflows use GitHub's own token for the repository, so a plain `git push` is
enough; nothing has to be signed in to `gh`.
