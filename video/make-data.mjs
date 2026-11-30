// Bundles the real captured data into assets/data.js (file:// pages cannot fetch()).
import fs from 'node:fs';
const data = {
  diff: fs.readFileSync('assets/capture/diff.txt', 'utf8').split('\n'),
  boxes: JSON.parse(fs.readFileSync('assets/capture/boxes.json', 'utf8')),
  scan: JSON.parse(fs.readFileSync('assets/scan.json', 'utf8')),
};
fs.writeFileSync('assets/data.js', 'window.DATA = ' + JSON.stringify(data) + ';\n');
console.log('data.js', data.diff.length, 'diff lines');
