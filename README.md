# SourcetrailGolangIndexer

Golang Indexer for Sourcetrail.

![](./img/println.png)

## Description

The SourcetrailGolangIndexer is a language extension for Sourcetrail that provides support for Golang. Although this project is still in its early stages, it allows you to generate an accurate call graph for your Golang project.
## Setup

Tested on Linux x86-64. You need Go 1.26 or later, `git`, `cmake`, a C/C++ compiler and [Sourcetrail](https://github.com/CoatiSoftware/Sourcetrail).

```sh
./scripts/build-native.sh         # once: downloads and builds SourcetrailDB at a pinned commit
./run.sh                          # indexes ./example, then opens Sourcetrail
./run.sh /path/to/your/module     # indexes all the packages under a directory
./run.sh /path/to/your/module -all
```

By default, the index contains the functions of your module, the calls they make and the functions they call. With `-all`, it also contains the calls made inside the dependencies and the standard library, which is much larger.

The index is written to `cg.srctrldb` in the indexed directory. It embeds a copy of the source code, so do not commit it.

If a package or one of its dependencies does not compile, indexing fails and the previous index is kept.

To run the tests, build the native library, then run `go test ./indexer`. The tests that read the database are skipped if the `sqlite3` command is missing.

Once you have executed the `run.sh` script, you should have the following:

![](./img/example.png)

For information on how to use Sourcetrail, please refer to its official website.

## TOOD

- Add support for class hierachy.

## WARNING

As of March 10th, 2022, I have completed a runnable version of this extension, which was finalized in April 2021. However, I discovered that the master branch of the project has since been archived, meaning I cannot make a pull request. Unfortunately, this also means that there will be no further progress on the project.

Additionally, there are other heuristic projects like goplantuml that perform similar functions, but with standard plantuml output. You may find these projects to be more suitable for your needs.
