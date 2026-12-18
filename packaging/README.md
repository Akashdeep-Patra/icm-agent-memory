# Packaging

`tools/packagegen` turns a release version and `SHA256SUMS` into manifests for:

- Homebrew (`icm.rb`), published to [Akashdeep-Patra/homebrew-tap](https://github.com/Akashdeep-Patra/homebrew-tap)
- Scoop (`icm.json`), published to [Akashdeep-Patra/scoop-bucket](https://github.com/Akashdeep-Patra/scoop-bucket)
- winget (`icm.yaml`, `icm.installer.yaml`, `icm.locale.en-US.yaml`)

The release workflow runs the generator for every release. When the `PACKAGE_REPO_TOKEN` secret is set, it also pushes the Homebrew formula and Scoop manifest to their repositories.

Generate locally:

```bash
go run ./tools/packagegen -version 1.2.0 -sums dist/SHA256SUMS -out dist/packages
```
