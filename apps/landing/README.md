# OpenTickly Landing

This app is the public OpenTickly introduction site built with Fumadocs on top of the React Router SPA template.

Run it from the repository root:

```bash
vp run landing#dev
```

## Release cutover

The release workflow matches the live homepage to its published Landing image and supplies that image by digest to the Docker build. The new image serves its own HTML and keeps the preceding image’s own hashed assets for browsers that already loaded the old HTML. Assets carried from an earlier release expire from the image at the following cutover.

To exercise a cutover, extract `/app/dist` from two successive published Landing images using `docker create` and `docker cp`. Supply the earlier and later directories to the Chromium fixture. It serves the earlier HTML with the later package’s assets and verifies the homepage screenshot switcher after hydration. For a local Docker export of the new package, point `LANDING_NEXT_DIST` at the exported `/app/dist` and keep the adjacent `landing-assets.json` so the fixture tests the package as built.

```bash
LANDING_PREVIOUS_DIST=/path/to/earlier/dist LANDING_NEXT_DIST=/path/to/later/dist \
  vp test run apps/landing/release-assets.test.mjs
```
