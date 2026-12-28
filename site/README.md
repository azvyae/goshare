# goshare.azvya.dev

The website of GoShare, built by one Bun script into static files and served by the Cloudflare Worker `goshare-web`.

```sh
bun install
bun run dev      # http://localhost:4186
bun test
bun run build    # writes ./build
```

- Every sentence is in `src/copy.ts`, in Indonesian and English. Indonesian lives at the root, English under `/en/`.
- The version and the download links come from `VERSION` at the top of the repository.
- After changing a page's heading, run `bun scripts/og.ts` to draw the share images again.
- A push to `main` puts the site live through Cloudflare Workers Builds.
