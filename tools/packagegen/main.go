// Command packagegen renders package manager manifests from release checksums.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const repo = "Akashdeep-Patra/icm-agent-memory"

type checksums map[string]string

func main() {
	version := flag.String("version", "", "release version without a leading v, for example 1.2.0")
	sumsPath := flag.String("sums", "", "path to SHA256SUMS")
	outDir := flag.String("out", "", "output directory")
	flag.Parse()

	if *version == "" || *sumsPath == "" || *outDir == "" {
		fmt.Fprintln(os.Stderr, "usage: packagegen -version 1.2.0 -sums SHA256SUMS -out DIR")
		os.Exit(2)
	}
	versionValue := strings.TrimPrefix(strings.TrimSpace(*version), "v")
	sums, err := readSums(*sumsPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
	required := []string{
		"icm-darwin-amd64",
		"icm-darwin-arm64",
		"icm-linux-amd64",
		"icm-linux-arm64",
		"icm-windows-amd64.exe",
		"icm-windows-arm64.exe",
	}
	for _, name := range required {
		if sums[name] == "" {
			fmt.Fprintf(os.Stderr, "error: checksum for %s is missing from %s\n", name, *sumsPath)
			os.Exit(1)
		}
	}
	files := map[string]string{
		"icm.rb":                homebrewFormula(versionValue, sums),
		"icm.json":              scoopManifest(versionValue, sums),
		"icm.yaml":              wingetVersion(versionValue),
		"icm.installer.yaml":    wingetInstaller(versionValue, sums),
		"icm.locale.en-US.yaml": wingetLocale(versionValue),
	}
	if err := os.MkdirAll(*outDir, 0o755); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
	for name, content := range files {
		path := filepath.Join(*outDir, name)
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			os.Exit(1)
		}
	}
}

func readSums(path string) (checksums, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	sums := checksums{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) != 2 {
			continue
		}
		name := strings.TrimPrefix(fields[1], "*")
		sums[name] = fields[0]
	}
	return sums, sc.Err()
}

func releaseURL(version, asset string) string {
	return fmt.Sprintf("https://github.com/%s/releases/download/v%s/%s", repo, version, asset)
}

func homebrewFormula(version string, sums checksums) string {
	block := func(osName string, intelAsset, armAsset string) string {
		var b strings.Builder
		fmt.Fprintf(&b, "  on_%s do\n", osName)
		fmt.Fprintf(&b, "    if Hardware::CPU.intel?\n")
		fmt.Fprintf(&b, "      url %q\n", releaseURL(version, intelAsset))
		fmt.Fprintf(&b, "      sha256 %q\n", sums[intelAsset])
		b.WriteString("    else\n")
		fmt.Fprintf(&b, "      url %q\n", releaseURL(version, armAsset))
		fmt.Fprintf(&b, "      sha256 %q\n", sums[armAsset])
		b.WriteString("    end\n")
		b.WriteString("  end\n")
		return b.String()
	}
	return "# typed: false\n# frozen_string_literal: true\n\n" +
		"class Icm < Formula\n" +
		"  desc \"Portable memory, local knowledge graph, and safe cleanup for coding agents\"\n" +
		fmt.Sprintf("  homepage \"https://github.com/%s\"\n", repo) +
		fmt.Sprintf("  version %q\n", version) +
		"  license \"MIT\"\n\n" +
		block("macos", "icm-darwin-amd64", "icm-darwin-arm64") + "\n" +
		block("linux", "icm-linux-amd64", "icm-linux-arm64") + "\n" +
		"  def install\n" +
		"    bin.install Dir[\"icm-*\"].first => \"icm\"\n" +
		"  end\n\n" +
		"  test do\n" +
		"    assert_match \"icm #{version}\", shell_output(\"#{bin}/icm version\")\n" +
		"  end\n" +
		"end\n"
}

func scoopManifest(version string, sums checksums) string {
	return fmt.Sprintf(`{
  "version": "%s",
  "description": "Portable memory, local knowledge graph, and safe cleanup for coding agents",
  "homepage": "https://github.com/%s",
  "license": "MIT",
  "architecture": {
    "64bit": {
      "url": "%s#/icm.exe",
      "hash": "%s"
    },
    "arm64": {
      "url": "%s#/icm.exe",
      "hash": "%s"
    }
  },
  "bin": "icm.exe",
  "checkver": {
    "github": "https://github.com/%s"
  },
  "autoupdate": {
    "architecture": {
      "64bit": {
        "url": "https://github.com/%s/releases/download/v$version/icm-windows-amd64.exe#/icm.exe"
      },
      "arm64": {
        "url": "https://github.com/%s/releases/download/v$version/icm-windows-arm64.exe#/icm.exe"
      }
    }
  }
}
`, version, repo, releaseURL(version, "icm-windows-amd64.exe"), sums["icm-windows-amd64.exe"],
		releaseURL(version, "icm-windows-arm64.exe"), sums["icm-windows-arm64.exe"], repo, repo, repo)
}

func wingetVersion(version string) string {
	return fmt.Sprintf(`# yaml-language-server: $schema=https://aka.ms/winget-manifest.version.1.28.0.schema.json
PackageIdentifier: AkashdeepPatra.IcmAgentMemory
PackageVersion: %s
DefaultLocale: en-US
ManifestType: version
ManifestVersion: 1.28.0
`, version)
}

func wingetInstaller(version string, sums checksums) string {
	return fmt.Sprintf(`# yaml-language-server: $schema=https://aka.ms/winget-manifest.installer.1.28.0.schema.json
PackageIdentifier: AkashdeepPatra.IcmAgentMemory
PackageVersion: %s
InstallerType: portable
Commands:
  - icm
Installers:
  - Architecture: x64
    InstallerUrl: %s
    InstallerSha256: %s
  - Architecture: arm64
    InstallerUrl: %s
    InstallerSha256: %s
ManifestType: installer
ManifestVersion: 1.28.0
`, version, releaseURL(version, "icm-windows-amd64.exe"), sums["icm-windows-amd64.exe"],
		releaseURL(version, "icm-windows-arm64.exe"), sums["icm-windows-arm64.exe"])
}

func wingetLocale(version string) string {
	return fmt.Sprintf(`# yaml-language-server: $schema=https://aka.ms/winget-manifest.defaultLocale.1.28.0.schema.json
PackageIdentifier: AkashdeepPatra.IcmAgentMemory
PackageVersion: %s
PackageLocale: en-US
Publisher: Akashdeep Patra
PublisherUrl: https://github.com/Akashdeep-Patra
PrivacyUrl: https://github.com/%s/blob/main/PRIVACY.md
PackageName: icm-agent-memory
PackageUrl: https://github.com/%s
License: MIT
LicenseUrl: https://github.com/%s/blob/main/LICENSE
ShortDescription: Portable memory, local knowledge graph, and safe cleanup for coding agents
Description: Portable memory, a local knowledge graph, and safe cleanup for coding agents. Keeps lessons in plain files inside your repository and shares them across sessions, agents, and operating systems.
ManifestType: defaultLocale
ManifestVersion: 1.28.0
`, version, repo, repo, repo)
}
