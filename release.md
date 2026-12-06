# Releasing tailserve

Tag `main` and push the tag:

```sh
git switch main && git pull
git tag -s vX.Y.Z -m "vX.Y.Z"
git push origin vX.Y.Z
```

The tag starts the [Release workflow](.github/workflows/release.yml), which publishes the GitHub Release and updates the Homebrew cask.
