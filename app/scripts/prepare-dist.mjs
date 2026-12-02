import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const rootDir = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const vendorDir = path.join(rootDir, 'dist', 'vendor');
const threeRoot = path.join(rootDir, 'node_modules', 'three');

const files = [
  {
    src: path.join(threeRoot, 'build', 'three.module.min.js'),
    dest: 'three.module.min.js',
    transform: null,
  },
  {
    src: path.join(threeRoot, 'examples', 'jsm', 'controls', 'OrbitControls.js'),
    dest: 'OrbitControls.js',
    transform: (text) => text.replace(/from\s+['"]three['"];/, "from './three.module.min.js';"),
  },
  {
    src: path.join(threeRoot, 'examples', 'jsm', 'loaders', 'TGALoader.js'),
    dest: 'TGALoader.js',
    transform: (text) => text.replace(/from\s+['"]three['"];/, "from './three.module.min.js';"),
  },
  {
    src: path.join(threeRoot, 'examples', 'jsm', 'loaders', 'ColladaLoader.js'),
    dest: 'ColladaLoader.js',
    transform: (text) =>
      text
        .replace(/from\s+['"]three['"];/, "from './three.module.min.js';")
        .replace(/from\s+['"]\.\.\/loaders\/TGALoader\.js['"];/, "from './TGALoader.js';"),
  },
];

fs.mkdirSync(vendorDir, { recursive: true });

for (const file of files) {
  if (!fs.existsSync(file.src)) {
    console.error(`Missing Three.js file: ${file.src}. Run npm install first.`);
    process.exit(1);
  }
  if (file.transform) {
    const content = file.transform(fs.readFileSync(file.src, 'utf8'));
    fs.writeFileSync(path.join(vendorDir, file.dest), content, 'utf8');
  } else {
    fs.copyFileSync(file.src, path.join(vendorDir, file.dest));
  }
}

console.log('Prepared dist/vendor Three.js modules (core, OrbitControls, ColladaLoader, TGALoader)');

const iconSrc = path.join(rootDir, 'src-tauri', 'icons', '128x128.png');
if (fs.existsSync(iconSrc)) {
  fs.copyFileSync(iconSrc, path.join(rootDir, 'dist', 'icon.png'));
}
