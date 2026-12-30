# Filesystem identity on macOS and Linux

Each new directory scan attempts to record its filesystem UUID in the existing drive fingerprint. On macOS, ColdShelf finds the mount point of the selected folder and reads the VolumeUUID from diskutil. Linux uses findmnt. Both calls are local. No marker file is created. A rescan with a recorded UUID checks it before indexing and again before publishing the snapshot. A missing or changed UUID stops that rescan.

Only standard nonzero UUIDs qualify. Existing catalogs without an identity, EFU imports, unsupported drivers and mounts without a usable UUID remain unbound. The drive page shows the UUID when available. Keep catalogs and exports private.

A UUID identifies a filesystem, not a physical disk. Cloning can duplicate it, formatting can change it, and a disk can host multiple volumes. Label the enclosure and record that physical ID in tags or notes. Use a separate catalog entry for each folder you track independently. Selecting a different directory on the same filesystem passes the UUID check and replaces the latest view for that entry.

For example, scan a single directory with a metadata-only pass first.

```sh
coldshelf scan /Volumes/Archive/Photos --name Photos --hash none
coldshelf scan /Volumes/Archive/Photos --drive Photos --hash full
```

Use the same scan root and exclusions for subsequent comparisons. Only full SHA-256 fingerprints qualify for exact duplicate detection.
