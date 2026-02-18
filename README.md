# Cloudinary CLI

A Go CLI for the Cloudinary API, built with Cobra. Supports uploads, listing, resource metadata retrieval, deletion, and transformation URL generation.

## Build

```bash
go build -o cloudinary ./main.go
```

## Install

```bash
sudo cp cloudinary /usr/local/bin/
# or user-local:
mkdir -p ~/.local/bin
cp cloudinary ~/.local/bin/
```

## Configuration

Set credentials via `CLOUDINARY_URL` or the separate env vars:

```bash
export CLOUDINARY_URL="cloudinary://<api_key>:<api_secret>@<cloud_name>"
# or
export CLOUDINARY_API_KEY="..."
export CLOUDINARY_API_SECRET="..."
export CLOUDINARY_CLOUD_NAME="..."
```

## Commands

- `cloudinary upload <file|-` — upload an image/video/raw (stdin supported)
  - Flags: `--folder`, `--tags`, `--transformation`, `--resourceType` (image/video/raw)
- `cloudinary list [--prefix] [--maxResults] [--resourceType]` — list resources
- `cloudinary resource <publicId> [--resourceType]` — get metadata
- `cloudinary delete <publicId> [--resourceType] [--invalidate]` — delete
- `cloudinary transform <publicId> <transformation> [--resourceType] [--format]` — generate URL

All commands (except `transform`) require credentials. They output JSON. Transform prints a URL to stdout.

## Notes

- Follows the `api2cli` recipe: single-file main.go, embedded http client, config from env or file (optional `~/.config/cloudinary/config.json` not implemented yet).
- Uses Basic Auth with API key/secret.
- Batch operations not yet implemented; can be added if needed.
