# URLInsane

[![Go Report Card](https://goreportcard.com/badge/github.com/rangertaha/urlinsane?style=flat-square)](https://goreportcard.com/report/github.com/rangertaha/urlinsane) [![Build Status](https://github.com/rangertaha/urlinsane/actions/workflows/go.yml/badge.svg)](https://github.com/rangertaha/urlinsane/actions/workflows/go.yml)

Urlinsane is a tool for detecting domain typosquatting and supporting OSINT investigations, designed to operate on multilingual target domains. It helps identify threats such as typosquatting, brandjacking, URL hijacking, phishing, fraud, corporate espionage, supply chain attacks, and more. This command-line tool generates and scans for potential typosquatting variants of a domain, assisting in uncovering and mitigating security risks.

It's inspired by [URLCrazy](https://morningstarsecurity.com/research/urlcrazy), [Dnstwist](https://github.com/elceef/dnstwist), and a few other libraries and tools I was researching at the time.

* Works on domains, emails, packages, repos and usernames
* 32 typo algorithms (keyboard, homoglyph, homophone, bitflip, TLD and more)
* 113 languages and 203 keyboard layouts
* DNS, WHOIS, PTR, IDN and GeoIP lookups on each variant
* Checks if packages, repos and usernames exist on their registry
* Output as table, json, ndjson, csv or dot

Docs: https://rangertaha.github.io/urlinsane/

## Installation

This tool is primarily intended for Linux operating systems.

Download an archive for your platform from the [releases page](https://github.com/rangertaha/urlinsane/releases). There are builds for Linux, macOS, Windows, FreeBSD, OpenBSD and NetBSD.

### Linux

Download the archive, check it and install the binary in /usr/local/bin

```bash
VER=0.9.0
curl -LO https://github.com/rangertaha/urlinsane/releases/download/v$VER/urlinsane-$VER-linux-amd64.tar.gz
curl -LO https://github.com/rangertaha/urlinsane/releases/download/v$VER/checksums.txt
sha256sum -c --ignore-missing checksums.txt
tar -xzf urlinsane-$VER-linux-amd64.tar.gz
sudo mv urlinsane-$VER-linux-amd64/urlinsane /usr/local/bin/urlinsane
```

### Go

```bash
go install github.com/rangertaha/urlinsane/cmd/urlinsane@latest
```

### Docker

```bash
docker run --rm rangertaha/urlinsane typo example.com
```

Keep the extracted dataset between runs with a volume

```bash
docker run --rm -v urlinsane:/home/nonroot/.config/urlinsane rangertaha/urlinsane typo example.com
```

## Usage

Generate variations of a target and gather information on them with the `typo` command

```bash
urlinsane typo example.com
```

The target type is detected from the string, so it's not just domains

```bash
urlinsane typo acme.com                 # domain
urlinsane typo bob@acme.com             # email: varies bob, acme.com and the address
urlinsane typo npm:lodash               # package on a registry
urlinsane typo github.com/acme/tool     # repo
urlinsane typo bobsmith                 # username
```

Add a scope to only vary part of the target

```bash
urlinsane typo username acme.com/bob    # vary only bob
urlinsane typo domain bob@acme.com      # vary only acme.com
```

Save the results or pipe them into other tools

```bash
urlinsane typo acme.com -o json | jq '.nodes[] | select(.exists=="live")'
urlinsane typo acme.com --save report.csv      # format from the extension
```

Use it in CI, it exits with `2` if a finding reaches the severity you set

```bash
urlinsane typo acme.com --fail-on high
```

### Options

`urlinsane typo [<scope>] <target> [flags]`

| Flag | Alias | Default | Description |
|------|-------|---------|-------------|
| `--depth` | `-d` | `3` | Lookup hops from the target |
| `--algorithm` | `-a` | all | Only use these algorithm IDs, `^id` to exclude |
| `--filter` | `-f` | | Filter report rows: `live`, `absent`, `unknown`, `untried`, `risk>SEV`, `type=NAME`, `depth<=N` |
| `--output` | `-o` | `table` | `table`, `json`, `ndjson`, `csv`, `dot` |
| `--save` | | | Write the report to a file, format from the extension |
| `--save-graph` | | | Save the scan so `urlinsane report <target>` can show it again |
| `--fail-on` | | | Exit `2` if a finding reaches this severity |
| `--verbose` | `-v` | | Show where each result came from |
| `--explain` | | | Print what would run without running it |
| `--list` | | | `types`, `relations`, `operators`, `algorithms`, `languages`, `keyboards`, `formats`, `filters` |

Exit codes are `0` clean, `1` error, `2` a finding at or above `--fail-on`.
See [docs/CLI.md](docs/CLI.md) for the full reference.

## Algorithms

| ID | Name | Applies to | Description |
|---|---|---|---|
| `aci` | Adjacent Character Insertion | any | Insert a character adjacent on the keyboard |
| `acs` | Adjacent Character Substitution | any | Replace a character with a keyboard neighbour |
| `afx` | Affix Squatting | package, repo, username | Add a prefix or suffix |
| `bf` | Bit Flipping | any | Flip one bit of a character (bitsquatting) |
| `cb` | Combo Squatting | any | Add a common keyword |
| `cm` | Common Misspellings | any | Use a known misspelling for the language |
| `cns` | Cardinal Substitution | any | Swap a number for its word and back |
| `co` | Character Omission | any | Drop a character |
| `cr` | Character Repetition | any | Double a character |
| `cs` | Character Swapping | any | Swap two adjacent characters |
| `dhs` | Dot Hyphen Substitution | any | Swap dots and hyphens |
| `di` | Dot Insertion | any | Insert a period |
| `do` | Dot Omission | any | Remove a period |
| `fsd` | Delegated Subdomain | domain | Use a free subdomain host: `paypal.duckdns.org` |
| `gi` | Grapheme Insertion | any | Insert a grapheme from the language |
| `gr` | Grapheme Replacement | any | Replace a grapheme with another |
| `hi` | Hyphen Insertion | any | Insert a hyphen |
| `ho` | Hyphen Omission | any | Remove a hyphen |
| `hr` | Homoglyph Replacement | any | Replace a character with one that looks the same |
| `hs` | Homophone Substitution | any | Replace a word with one that sounds the same |
| `nsc` | Namespace Confusion | package, repo | Move a name to another namespace or scope |
| `ons` | Ordinal Substitution | any | Swap a number for its ordinal word and back |
| `rar` | Repetition Adjacent Replacement | any | Double a character then swap one for a neighbour |
| `sep` | Separator Substitution | package, repo, username | Swap the separator |
| `si` | Subdomain Insertion | domain | Insert a subdomain |
| `sld` | Wrong Second-Level Domain | domain | Swap the second level: `bbc.co.uk` to `bbc.org.uk` |
| `sp` | Singular Pluralise | any | Make a word singular or plural |
| `tld` | Wrong TLD | domain | Use a different TLD |
| `tos` | Token Order Swap | any | Reorder the words: `shop-online` to `online-shop` |
| `tli` | TLD Insertion | domain | Add a suffix: `example.com.br` |
| `vs` | Vowel Swapping | any | Swap one vowel for another |
| `xhs` | Cross-language Homophone | any | Same sound in another language: `youtube` to `yutup` |

`urlinsane typo --list algorithms` prints this table for your build.

## Languages and Keyboards

Languages and keyboard layouts are data, not code. A language is a directory
under `datasets/languages/<lang>/` with files like `numeral.lst`, `homoglyph.lst`
and `homophone.lst`. Keyboards are layouts in `pkg/kb`.

To add or change a language, edit its files and import them into the dataset database

```bash
go run ./cmd/datasets import datasets
```

List what your build has

```bash
urlinsane typo --list languages
urlinsane typo --list keyboards
```

GeoIP lookups need the MaxMind database in `~/.config/urlinsane/`, otherwise
`geo` is skipped.

## Design

The engine builds a graph of the target, its variants and what was found about them.
Each lookup (DNS, WHOIS, registry checks) runs on whatever data it applies to, so
new ones can be added without changing the order of anything. A lookup that can't
reach a registry reports `unknown` instead of `absent`.

Scans are saved as a content-addressed graph, so two scans can be compared to see
what changed. See [docs/DESIGN.md](docs/DESIGN.md) and [docs/KB.md](docs/KB.md)
for the details.

## TODO

* Flags in the spec that aren't built yet: `--quiet`, `--why`, `--ledger`, `--tui`, `--ttl`/`--resume`
* Keyboard model with layer shifting
* DNS queries against multiple DNS servers
* Download dataset updates instead of embedding them in the binary
* LLM help for building language datasets and scoring variants
* Share confirmed typosquats back to a common dataset

## Other Tools

| Name  | Language | Description |
|-------|-----------|------------|
| [Urlcrazy](https://github.com/urbanadventurer/urlcrazy) | Ruby | URLCrazy is an OSINT tool to generate and test domain typos or variations to detect or perform typo squatting, URL hijacking, phishing, and corporate espionage. |
| [DNSTwist](https://github.com/elceef/dnstwist) | Python | Domain name permutation engine for detecting homograph phishing attacks, typo squatting, and brand impersonation |
| [DomainFuzz](https://github.com/monkeym4ster/DomainFuzz) | JavaScript | Domain name permutation engine for detecting typo squatting, phishing and corporate espionage |

## Authors

* [Rangertaha](https://github.com/rangertaha)

## License

This project is licensed under the GPLv3 License - see the [LICENSE](LICENSE) file for details
