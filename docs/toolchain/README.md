# JavaScript and TypeScript toolchain

Vite+ is pinned to 1.12.0 in the workspace catalog and build images. The underlying package manager is pnpm 12.31.0, with one workspace lockfile. CI installs dependencies with `vp install --frozen-lockfile`; it must not regenerate dependency resolution during a build.

Run commands from the repository root:

| Command | Scope |
| --- | --- |
| `vp install --frozen-lockfile` | Install the workspace from its lockfile |
| `vp run check` | Generate framework types and Worker content, then run formatting, lint, type checks and package checks |
| `vp run test:unit` | Generate Worker content and run the root Vitest suite |
| `vp run test` | Unit and package tests, including browser tests that require a running backend |
| `vp run build` | Build workspace packages in dependency order, including React Router/Fumadocs and the website PWA |
| `vp run test:e2e:website` | Browser suite against the configured real application |
| `vp run test:cli` | CLI integration suite against the configured real application |

`vp check`, `vp test` and `vp build` are built-in commands. They do not run the corresponding project scripts. Runner options precede the task name: use `vp run -r build`, not `vp run build -r`. Pass task arguments directly after the task name, e.g. `vp run test:e2e:website e2e/app-shell.spec.ts --workers=1`; an extra `--` is forwarded to Playwright and can prevent its options from being parsed. Package-specific framework commands run through `vp exec`; Node scripts use `vp exec node` so they also work with the project-local CLI.

`generate:checks` makes a clean checkout ready for static analysis. React Router route types and Worker announcement content must exist before type checking. Generated files stay owned by their generators. Vitest v5 uses `@testing-library/jest-dom/vitest` type augmentation. The migrated `clearMocks: false` settings preserve previous mock-history behavior.

The update Worker uses its pinned Cloudflare CLI and Cloudflare Vite plugin via the [Worker scripts](../../apps/update-worker/README.md#deploying). Its deploy workflow validates production and staging with credential-free dry runs before publishing production.

Database, browser and CLI acceptance remain uncached. `vp run check` and `vp run test:unit` do not prove that these runtime flows passed. For pull requests targeting `main` and pushes to `main`, CI runs `vp run check` and `vp run build`. Version-tag releases and manually dispatched release or deploy workflows run the full suite before publishing. The suite covers backend tests with PostgreSQL and Redis, root Vitest with Chromium, website E2E, CLI and Python SDK integration, and schema verification. Automatic deployments triggered by pushes to `main` keep their local checks and configuration validation.

Nightly runs on the default branch daily at 03:18 UTC and supports manual dispatch. It skips when the previous Nightly tag already points to the run's commit. Otherwise, it increments the patch of the highest stable version tag reachable from that commit and adds `-nightly.<run_number>`. Nightly dispatches the Docker release workflow on the new tag. The Docker release workflow runs the full suite before publishing the versioned and `nightly` Docker tags and a GitHub prerelease.

Docker build stages use the pinned Vite+ image and frozen installs. Runtime images keep their existing deployment behavior; the landing runtime copies the production dependency tree from the audited workspace lockfile, without the development toolchain. This preserves security overrides for the static server instead of resolving an independent global install.

The website uses `@vitejs/plugin-react` 6 and `@rolldown/plugin-babel` with `reactCompilerPreset({ target: "19" })`, following the React Compiler installation guide. pnpm keeps its 24-hour minimum release age; the one exact daily Cloudflare types version is recorded as an exception. Dependency build scripts are allowed only for esbuild and workerd.

## Documentation and API generation

The landing Vite plugin compiles Fumadocs MDX collections from the macro in
`app/lib/source.ts`. Server loaders own the localized page tree, processed
Markdown and search index. Browser routes load the matching page by its
collection path. No install-time collection files are required.

Kubb generates types and operations for each specification under
`apps/website/src/shared/api/generated`. The application owns the Fetch
transport, base URLs, serialization, trace propagation and error handling.
All requests keep the existing data/error result contract and same-origin
credentials. Only the transport consumes response bodies. Use
`vp run generate:website-api` to refresh clients and
`vp run generate:website-api:verify` to check for drift. Type checking and
generation both use TypeScript 7.
