// Optional: embeds the icon and version info into a built Windows exe.
// cd scripts/icon && npm i resedit@2.0.3 && node stamp.mjs ../../SovereigntyEngine.exe
import * as ResEdit from 'resedit';
import * as PELibrary from 'pe-library';
import fs from 'fs';
const [,, exe] = process.argv;
const data = fs.readFileSync(exe);
const e = PELibrary.NtExecutable.from(data, { ignoreCert: true });
const res = PELibrary.NtExecutableResource.from(e);
const ico = ResEdit.Data.IconFile.from(fs.readFileSync(new URL('./app.ico', import.meta.url)));
ResEdit.Resource.IconGroupEntry.replaceIconsForResource(res.entries, 1, 1033, ico.icons.map(i => i.data));
const vi = ResEdit.Resource.VersionInfo.createEmpty();
vi.setFileVersion(3,0,0,0,1033); vi.setProductVersion(3,0,0,0,1033);
vi.setStringValues({lang:1033,codepage:1200},{
 CompanyName:'Panacea Vista Solutions', FileDescription:'Sovereignty Engine Suite',
 ProductName:'Sovereignty Engine Suite', FileVersion:'3.0.0', ProductVersion:'3.0.0',
 OriginalFilename:exe.split('/').pop(), LegalCopyright:'© 2026 Panacea Vista Solutions'});
vi.outputToResourceEntries(res.entries);
res.outputResource(e);
fs.writeFileSync(exe, Buffer.from(e.generate()));
console.log('stamped', exe);
