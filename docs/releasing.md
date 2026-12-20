# Release Broomstick

The [Homebrew tap](https://github.com/TimMikeladze/homebrew-broomstick) keeps the Broomstick formula in `Formula/broomstick.rb`. Its URLs point to this repository's release archives for macOS 13 or newer.

1. Check out the commit to release on macOS with Go and Xcode or the Command Line Tools. Set `tag` to the new release tag and run this from a clean checkout.

   ```sh
   tag=v0.3.0
   commit=$(git rev-parse HEAD)
   out=$(mktemp -d)
   (
       set -e
       go test ./...
       go vet ./...
       for target in arm64:arm64 amd64:x86_64; do
           go_arch=${target%:*}
           mac_arch=${target#*:}
           dir="$out/$mac_arch"
           mkdir "$dir"
           env GOOS=darwin GOARCH="$go_arch" CGO_ENABLED=1 CC="clang -arch $mac_arch" \
               MACOSX_DEPLOYMENT_TARGET=13.0 go build -trimpath -ldflags="-s -w -X main.version=$tag" -o "$dir/broomstick" .
           codesign --force --sign - "$dir/broomstick"
           codesign --verify --strict "$dir/broomstick"
           cp LICENSE "$dir/"
           COPYFILE_DISABLE=1 tar -czf "$out/broomstick-$tag-macos-$mac_arch.tar.gz" -C "$dir" broomstick LICENSE
       done
       cd "$out"
       shasum -a 256 "broomstick-$tag-macos-arm64.tar.gz" "broomstick-$tag-macos-x86_64.tar.gz" > SHA256SUMS
       shasum -a 256 -c SHA256SUMS
   )
   ```

   Each archive holds the binary and `LICENSE`. Homebrew installs `LICENSE` into the keg on its own. Run `version`, `--help` and a scan of a small directory with both binaries before publishing. `version` must print the tag; `dev` means the `-ldflags` were dropped and the [update check](update-check.md) is off. The Intel binary runs under Rosetta on Apple silicon.

2. Publish the two archives and their checksum file.

   ```sh
   gh release create "$tag" --target "$commit" --title "Broomstick $tag" --notes-file "$notes" \
       "$out/broomstick-$tag-macos-arm64.tar.gz" \
       "$out/broomstick-$tag-macos-x86_64.tar.gz" "$out/SHA256SUMS"
   ```

   Set `notes` to the path to the release notes. The commit must already be on GitHub.

3. Update both URLs and checksums in `TimMikeladze/homebrew-broomstick`, then push the formula change. Verify the published tap.

   ```sh
   brew update
   brew install timmikeladze/broomstick/broomstick
   brew test timmikeladze/broomstick/broomstick
   ```

   For an existing install, use `brew upgrade timmikeladze/broomstick/broomstick` before running the test.
