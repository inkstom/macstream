const fs = require('node:fs');
const path = require('node:path');

const sizeLimit = 32 * 1024 * 1024;

function decompress(source) {
  const length = source.readUInt32LE(0);
  if (length > sizeLimit) throw new Error('DDB section exceeds the size limit');
  const result = Buffer.alloc(length);
  const window = Buffer.alloc(4096);
  let input = 5;
  let output = 0;
  let cursor = 0xfee;
  let flags = 0;
  function emit(byte) {
    result[output++] = byte;
    window[cursor] = byte;
    cursor = (cursor + 1) & 4095;
  }
  while (output < length) {
    flags >>>= 1;
    if ((flags & 256) === 0) flags = 0xff00 | source.readUInt8(input++);
    if (flags & 1) {
      emit(source.readUInt8(input++));
      continue;
    }
    const low = source.readUInt8(input++);
    const high = source.readUInt8(input++);
    const start = low | ((high & 240) << 4);
    const count = (high & 15) + 3;
    if (output + count > length) throw new Error('DDB compressed section overruns its length');
    for (let i = 0; i < count; i++) emit(window[(start + i) & 4095]);
  }
  return result;
}

function readDDB(file) {
  if (fs.statSync(file).size > sizeLimit) throw new Error('DDB file exceeds the size limit');
  const raw = fs.readFileSync(file);
  if (raw.toString('ascii', 10, 27) !== 'DiagTool DataCtrl') {
    throw new Error('Unexpected DDB signature in ' + path.basename(file));
  }
  const section = function(type) {
    if (type >= raw.readUInt8(9)) return null;
    const offset = raw.readUInt32LE(0x24 + type * 4);
    if (!offset) return null;
    if (raw.readUInt8(offset) !== type) throw new Error('Mismatched DDB section type ' + type);
    const compressed = raw.readUInt8(offset + 1);
    const count = raw.readUInt32LE(offset + 2);
    const length = raw.readUInt32LE(offset + 6);
    const payload = raw.subarray(offset + 10, offset + 10 + length);
    if (payload.length !== length || compressed > 1) throw new Error('Invalid DDB section bounds');
    return {count, data: compressed ? decompress(payload) : payload};
  };
  section.variant = raw.readUInt8(8);
  return section;
}

function* rows(section, width) {
  if (!section) return;
  if (section.count * width !== section.data.length) throw new Error('Unexpected DDB row width');
  for (let i = 0; i < section.count; i++) {
    yield section.data.subarray(i * width, (i + 1) * width);
  }
}

function variableItem(section, key) {
  if (!section || section.count * 6 > section.data.length) throw new Error('Invalid variable table');
  if (key < 1 || key > section.count) return Buffer.alloc(0);
  const slot = (key - 1) * 6;
  const start = section.count * 6 + section.data.readUInt32LE(slot);
  const end = start + section.data.readUInt16LE(slot + 4);
  if (end > section.data.length) throw new Error('Item extends beyond its table');
  return section.data.subarray(start, end);
}

function inspect(directory, ecuFile, ids, enumerate) {
  const strings = readDDB(path.join(directory, 'm_english.ddb'))(0);
  function label(key) {
    return variableItem(strings, key).toString('utf16le').replace(/\0.*$/s, '');
  }

  const ecu = readDDB(path.join(directory, ecuFile));
  const formattedID = id => '0x' + id.toString(16).toUpperCase().padStart(4, '0');
  const tests = new Set(Array.from(rows(ecu(67), 12), row => row.readUInt16LE(2)));
  tests.delete(0);
  const result = [];
  let index = 0;
  for (const row of rows(ecu(68), 64)) {
    const id = row.readUInt16LE(52);
    if (tests.has(id) && (!ids.size || ids.has(id))) {
      result.push({type: 68, row: index, id: formattedID(id), activeTest: label(row.readUInt32LE(12)),
        min: row.readInt32LE(0), max: row.readInt32LE(4)});
    }
    index++;
  }
  if (!ids.size && !enumerate) return result;

  // Type 62 carries multiple operation classes. Emit the raw metadata for the chosen IDs.
  index = 0;
  for (const row of rows(ecu(62), 64)) {
    const id = row.readUInt16LE(54);
    if (enumerate || (ids.has(id) && !tests.has(id))) {
      result.push({type: 62, row: index, id: formattedID(id), label: label(row.readUInt32LE(24)),
        min: row.readInt32LE(0), max: row.readInt32LE(4), flags: row.readUInt32LE(32),
        bitStart: row.readUInt16LE(44), bitEnd: row.readUInt16LE(46), joinedActiveTest: tests.has(id)});
    }
    index++;
  }
  return result;
}

function coverage(directory) {
  const result = [];
  for (const ecu of fs.readdirSync(directory).filter(name => /\.ddb$/i.test(name)).sort()) {
    const sections = readDDB(path.join(directory, ecu));
    if (sections.variant !== 2) continue;
    const type62 = sections(62);
    const type67 = sections(67);
    const type68 = sections(68);
    if (!type62 && !type67 && !type68) continue;
    if ([[type62, 64], [type67, 12], [type68, 64]].some(([section, width]) =>
      section && section.count * width !== section.data.length)) {
      result.push({ecu, layout: 'unmapped'});
      continue;
    }
    const defined = new Set(Array.from(rows(type67, 12), row => row.readUInt16LE(2)));
    defined.delete(0);
    const joined = Array.from(rows(type68, 64), row => row.readUInt16LE(52)).filter(id => defined.has(id));
    const identifiers = new Set(Array.from(rows(type62, 64), row => row.readUInt16LE(54)));
    identifiers.delete(0);
    result.push({ecu, fieldRows: type62?.count ?? 0, fieldIDs: identifiers.size,
      activeTestRows: joined.length, activeTestIDs: new Set(joined).size});
  }
  return result;
}

function lightingTemplates(directory) {
  const shared = readDDB(path.join(directory, 'toyota.ddb'));
  const ecu = 'jbunity_p5.ddb';
  const categories = Array.from(rows(shared(16), 76));
  const body = categories.find(row =>
    row.toString('utf16le', 0, 60).replace(/\0.*$/s, '').toLowerCase() === ecu);
  if (!body) throw new Error('Main Body ECU category is absent from the shared catalog');
  const group = body.readUInt16LE(68);
  const variable = shared(0);
  const frames = new Map(Array.from(rows(shared(17), 8), row => [row.readUInt16LE(0), row]));
  const selectors = new Map([
    [0x64, 'Active Test return control'],
    [0x9d, 'Active Test short-term adjustment'],
    [0xca, 'Data List read'],
    [0xdc, 'Application software identification read'],
    [0xdd, 'Active diagnostic session read'],
    [0x74, 'Customize write'],
  ]);
  const result = [];
  for (const row of rows(shared(18), 16)) {
    const selector = row.readUInt16LE(2);
    if (row.readUInt16LE(0) !== group || !selectors.has(selector)) continue;
    const frameID = row.readUInt16LE(6);
    const frame = frames.get(frameID);
    if (!frame) throw new Error('Missing communication frame ' + frameID);
    const send = variableItem(variable, frame.readUInt16LE(2));
    const receiveCheck = variableItem(variable, frame.readUInt16LE(6));
    result.push({ecu, group, selector: '0x' + selector.toString(16), operation: selectors.get(selector), frameID,
      sendTemplate: send.toString('hex'), receiveCheckTemplate: receiveCheck.toString('hex')});
  }
  return result;
}

try {
  const [directory, ecuFile, ...ids] = process.argv.slice(2);
  const enumerate = ids.length === 1 && ids[0] === '--enumerate';
  if (!directory || !ecuFile || (!enumerate && ids.some(id => !/^(?:0x)?[\da-f]{1,4}$/i.test(id)))) {
    throw new Error('Usage: node script/techstream-catalog.cjs DDB_DIRECTORY (ECU.ddb [HEX_ID ... | --enumerate] | --coverage | --main-body-templates)');
  }
  if (ecuFile.startsWith('--') && ids.length) throw new Error('This mode takes no identifiers');
  let messages;
  switch (ecuFile) {
    case '--coverage':
      messages = coverage(directory);
      break;
    case '--main-body-templates':
      messages = lightingTemplates(directory);
      break;
    default:
      messages = inspect(directory, ecuFile, new Set(enumerate ? [] : ids.map(id => parseInt(id, 16))), enumerate);
  }
  for (const message of messages) console.log(JSON.stringify(message));
  if (!messages.length) process.exitCode = 1;
} catch (error) {
  console.error(error.message);
  process.exitCode = 1;
}
