import { constants } from "node:fs";
import { copyFile, readFile, readdir, writeFile } from "node:fs/promises";
import { join } from "node:path";

const assetIndex = "landing-assets.json";
const hashedAsset = /^[\w.-]+-[\w-]{8,}\.[\w]+$/;

async function listAssets(release) {
  const files = await readdir(join(release, "dist/assets"), { withFileTypes: true });
  return files
    .filter((file) => file.isFile() && hashedAsset.test(file.name))
    .map((file) => file.name)
    .sort();
}

async function readPreviousAssets(release) {
  const index = await readFile(join(release, assetIndex), "utf8").catch((error) => {
    if (error.code === "ENOENT") return undefined;
    throw error;
  });
  if (index === undefined) return listAssets(release);

  const files = JSON.parse(index);
  if (
    !Array.isArray(files) ||
    !files.every((file) => typeof file === "string" && hashedAsset.test(file))
  ) {
    throw new Error("Invalid Landing asset index");
  }
  return files;
}

export async function retainPreviousLandingAssets({ current, previous }) {
  const currentAssets = await listAssets(current);
  if (currentAssets.length === 0) throw new Error("Landing build contains no hashed assets");

  if (previous !== undefined) {
    const previousAssets = await readPreviousAssets(previous);
    if (previousAssets.length === 0)
      throw new Error("Previous Landing release contains no hashed assets");

    for (const asset of previousAssets) {
      const source = join(previous, "dist/assets", asset);
      const target = join(current, "dist/assets", asset);
      await copyFile(source, target, constants.COPYFILE_EXCL).catch(async (error) => {
        if (error.code !== "EEXIST") throw error;
        const [sourceBytes, targetBytes] = await Promise.all([readFile(source), readFile(target)]);
        if (!sourceBytes.equals(targetBytes))
          throw new Error(`Conflicting Landing asset: ${asset}`);
      });
    }
  }

  await writeFile(join(current, assetIndex), `${JSON.stringify(currentAssets)}\n`);
}
