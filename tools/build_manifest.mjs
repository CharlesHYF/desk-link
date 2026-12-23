/**
 * 生成应用内更新使用的清单并签名，格式与 update.rs 的核对方式一致
 * 创建日期：2026-12-23
 * 修改日期：2026-12-23
 *
 * 用法：node tools/build_manifest.mjs <版本号> <安装包> <下载目录网址> <输出文件>
 * 私钥是 PEM 格式，从环境变量 UPDATE_SIGNING_KEY 或 UPDATE_SIGNING_KEY_FILE 指向的文件读取
 */

import crypto from "node:crypto";
import fs from "node:fs";
import path from "node:path";

/**
 * 读取签名私钥，格式不对时停止
 */
function loadSigningKey() {
  const keyFile = process.env.UPDATE_SIGNING_KEY_FILE;
  const text = keyFile ? fs.readFileSync(keyFile, "utf8") : process.env.UPDATE_SIGNING_KEY;
  if (!text) {
    throw new Error("没有设置 UPDATE_SIGNING_KEY 或 UPDATE_SIGNING_KEY_FILE");
  }

  const signingKey = crypto.createPrivateKey(text);
  if (signingKey.asymmetricKeyType !== "ed25519") {
    throw new Error("更新签名私钥必须是 Ed25519");
  }

  return signingKey;
}

function main() {
  const [version, packagePath, baseUrl, outputPath] = process.argv.slice(2);
  if (!outputPath) {
    throw new Error("用法：build_manifest.mjs <版本号> <安装包> <下载目录网址> <输出文件>");
  }

  const sha256 = crypto.createHash("sha256").update(fs.readFileSync(packagePath)).digest("hex");
  const payload = Buffer.from(`desklink-update-v1\n${version}\n${sha256}\n`, "utf8");
  const manifest = {
    version,
    sha256,
    notes: process.env.RELEASE_NOTES ?? "",
    urls: [`${baseUrl}/${path.basename(packagePath)}`],
    sig: crypto.sign(null, payload, loadSigningKey()).toString("hex"),
  };
  fs.writeFileSync(outputPath, `${JSON.stringify(manifest, null, 2)}\n`);
  console.log(`[OK] ${outputPath}`);
}

try {
  main();
} catch (error) {
  console.error(`[ERROR] ${error.message}`);
  process.exit(1);
}
