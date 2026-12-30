# Exploring a catalog

Open a catalog card. The default list includes recursive byte totals. **Tree** expands branches independently. **Treemap** sizes tiles by logical file bytes, including subfolders. Files directly in the selected folder share one tile. Use the breadcrumb to move up. Totals count paths, including repeated content. They do not measure filesystem allocation or compression.

Select a file to see where the same size and full SHA-256 occur across the latest active snapshots. Open **Exact duplicates** to page through groups by file size. Choose **Repeated on one medium** for local duplicates, **Across media** for potential backup copies, or **All repeated hashes**. A group can belong to both filters. The disk count is approximate when serials are missing, reused by a USB bridge or entered inconsistently. Overlapping scan roots may also count one file twice. Never delete data based only on these counts.

**Compare folders** accepts a source and a backup, including different folders of one catalog. Leave the folder blank for the entire root. For example, select Photos on one side and Archive/Family on the other. The two prefixes are removed and the remaining paths compared exactly, including case. The bars show entry counts by immediate folder. Select a bar to drill down, or a status to filter the paged differences. Missing paths can have identical content elsewhere in the selected opposite root. An alternate path is evidence of matching bytes, not proof that a file was moved. Directories are compared by path. Links and files without full hashes cannot verify equal contents. Read errors are reported. An equal result applies only to the recorded entries and scan exclusions at the indicated snapshots.

## Identity and history

Each catalog entry represents one scan root. Its latest completed snapshot drives browsing. A rescan keeps prior snapshots in history. Deleted paths disappear from the latest view. A failed scan does not replace it. A completed scan can contain read errors. Check the history before acting on missing files.

Use **Edit identity** to set a physical disk serial. The serial is stored as a serial: tag in the existing schema. A direct Linux scan can identify a single disk with findmnt and lsblk. Shares, pools and minimal containers often expose no usable hardware identifier. Leave it blank for a logical pool. The same serial groups multiple roots on the same disk. Otherwise ColdShelf falls back to a filesystem UUID or catalog ID. See [filesystem identity](VOLUME-IDENTITY.md).

After reformatting, add a new catalog entry with the same serial and new volume UUID. Mark obsolete roots as retired in **Edit identity**. The new copies views exclude them. Their history, search results and original CLI queries remain available. The printed QR is an offline vCard with the serial or, if unknown, the catalog ID. No scan date or network service is involved. Saving the contact is optional. A serial can be private, so keep catalogs, exports and labels private.

## Build and deploy from this fork

Run from the repository root using Go as specified in go.mod. The static UI is embedded at build time.

```sh
go test ./...
go vet ./...
rev=$(git rev-parse --short HEAD)
mkdir -p bin/image
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w -X main.version=$rev" -o bin/image/coldshelf ./cmd/coldshelf
printf '%s\n' 'FROM scratch' 'COPY coldshelf /usr/local/bin/coldshelf' 'ENTRYPOINT ["/usr/local/bin/coldshelf"]' > bin/image/Dockerfile
docker build -t "coldshelf-local:$rev" bin/image
```

Use the target architecture. On a remote Docker host, transfer only the binary to the private Compose build directory and use its existing Dockerfile. Back up SQLite with the backup API and verify the backup. Keep the previous image and Compose file. Update the local image tag, run `docker compose build coldshelf` and `docker compose up -d --no-build coldshelf`. Verify the health endpoint, catalog counts and an existing snapshot. Keep the database on local storage, media mounts read-only and the HTTP service on loopback. A plain container restart keeps its old binary.

## Importing verified inventories

`go run ./cmd/catalog-pair -h` lists the options for generating a new private offline database. Use this only with trusted, independently measured source and read-back inventories. Each JSONL record contains a slash-separated relative path, size in bytes, mtime in Unix nanoseconds and hash as lowercase SHA-256 hex. Use zero size and an empty hash for directories. Symlinks also have a link field with the link target. Both manifests must have identical ordering, serialization and timestamps, and match the supplied SHA-256 digest. The helper reads only manifests and cannot establish how they were produced.

The command creates two separate catalog roots. It never updates a live database. Set the snapshot time and exclusions in the note and use distinct root names. Snapshot creation time is the time of catalog generation. Before merging, test the import against a closed backup copy. Preserve full hashes only for inventories you have independently verified. Keep the generated database for idempotent reimports because regenerating it assigns new root IDs.
