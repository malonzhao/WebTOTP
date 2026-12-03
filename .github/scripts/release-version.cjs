const fs = require('node:fs');
const cp = require('node:child_process');

const VERSION_PATTERN = /^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\n?$/;
const TAG_PATTERN = /^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$/;

const stable = name => {
  const m = typeof name === 'string' && TAG_PATTERN.exec(name);
  return m ? m.slice(1).map(BigInt) : null;
};
const compare = (a, b) => a.map((n, i) => (n > b[i]) - (n < b[i])).find(Boolean) || 0;

function parseVersion(raw) {
  const m = typeof raw === 'string' && VERSION_PATTERN.exec(raw);
  if (!m) throw Error(`VERSION must be a stable X.Y.Z with at most one trailing newline; found ${raw == null ? 'no VERSION file' : JSON.stringify(raw)}`);
  return m.slice(1).join('.');
}

function assertTag(tag) {
  if (!stable(tag)) throw Error(`Expected a stable vMAJOR.MINOR.PATCH tag; got ${JSON.stringify(tag ?? '')}`);
}

function decide({event, version = null, sha, previousVersion = null, tag = '', tags = [], onMain = false}) {
  if (event === 'main') {
    if (version === previousVersion) return {release: false, createTag: false, tag: '', sha};
    const current = parseVersion(version);
    const name = `v${current}`;
    const existing = tags.find(t => t.name === name);
    if (existing && existing.sha !== sha) throw Error(`${name} already exists on another commit (${existing.sha}); this version was already released`);
    const latest = tags.filter(t => t.name !== name).map(t => stable(t.name)).filter(Boolean)
      .reduce((max, v) => !max || compare(v, max) > 0 ? v : max, null);
    if (latest && compare(stable(name), latest) <= 0) throw Error(`${current} is not higher than the latest release ${latest.join('.')}`);
    return {release: true, createTag: !existing, tag: name, sha};
  }
  if (event === 'tag' || event === 'dispatch') {
    assertTag(tag);
    const current = parseVersion(version);
    if (`v${current}` !== tag) throw Error(`Tag ${tag} does not match VERSION ${current}`);
    if (!onMain) throw Error(`Release commit ${sha} must belong to main`);
    return {release: true, createTag: false, tag, sha};
  }
  throw Error(`Unsupported release event ${JSON.stringify(event)}`);
}

function git(args, encoding = 'utf8') {
  const r = cp.spawnSync('git', args, {encoding, maxBuffer: 64 * 1024 * 1024});
  if (r.error) throw Error(`git ${args.join(' ')} could not run: ${r.error.message}`);
  return r;
}

function gitOut(args, encoding) {
  const r = git(args, encoding);
  if (r.status !== 0) throw Error(`git ${args.join(' ')} exited with ${r.status}: ${String(r.stderr).trim()}`);
  return r.stdout;
}

function gitStatus(args, meaning) {
  const r = git(args);
  if (r.status === 0 || r.status === 1) return r;
  throw Error(`git ${args.join(' ')} exited with ${r.status} while ${meaning}: ${r.stderr.trim()}`);
}

function chooseBase(before, resolve) {
  const usable = typeof before === 'string' && before !== '' && !/^0+$/.test(before);
  const sha = usable ? resolve(before) : null;
  return sha ? {source: 'push before', sha} : {source: 'first parent', sha: null};
}

function readPushBefore(path) {
  if (!path) return null;
  let event;
  try {
    event = JSON.parse(fs.readFileSync(path, 'utf8'));
  } catch (error) {
    throw Error(`Could not read the push event from ${path}: ${error.message}`);
  }
  return event?.before ?? null;
}

function describeBase(base) {
  return base.sha ? `${base.sha} (${base.source})` : `an empty tree (no ${base.source})`;
}

function readVersion(rev) {
  const entry = gitOut(['ls-tree', '-z', rev, '--', 'VERSION']);
  if (!entry) return null;
  if (entry.split(' ')[1] !== 'blob') throw Error(`VERSION at ${rev} is not a file`);
  return gitOut(['cat-file', 'blob', `${rev}:VERSION`], 'latin1');
}

function listTags() {
  const format = '%(refname:strip=2)%00%(objecttype)%00%(objectname)%00%(*objecttype)%00%(*objectname)';
  return gitOut(['for-each-ref', `--format=${format}`, 'refs/tags']).split('\n').filter(Boolean).map(line => {
    const [name, type, id, peeledType, peeledId] = line.split('\0');
    if (type === 'commit') return {name, sha: id};
    if (peeledType === 'commit') return {name, sha: peeledId};
    const r = gitStatus(['rev-parse', '--verify', '-q', `${id}^{commit}`], `peeling tag ${name}`);
    return {name, sha: r.status === 0 ? r.stdout.trim() : id};
  });
}

function readInputs(env) {
  const name = env.GITHUB_EVENT_NAME || '';
  const ref = env.GITHUB_REF || '';
  if (name === 'push' && ref === 'refs/heads/main') {
    if (!env.GITHUB_SHA) throw Error('GITHUB_SHA is not set');
    if (gitOut(['rev-parse', '--is-shallow-repository']).trim() === 'true') throw Error('The checkout is shallow; the release check needs fetch-depth 0');
    const sha = gitOut(['rev-parse', '--verify', `${env.GITHUB_SHA}^{commit}`]).trim();
    let base = chooseBase(readPushBefore(env.GITHUB_EVENT_PATH), before => {
      const r = gitStatus(['rev-parse', '--verify', '-q', `${before}^{commit}`], `resolving the push before commit ${before}`);
      return r.status === 0 ? r.stdout.trim() : null;
    });
    if (!base.sha) {
      const parent = gitStatus(['rev-parse', '--verify', '-q', `${sha}^1`], `finding the parent of ${sha}`);
      base = {...base, sha: parent.status === 0 ? parent.stdout.trim() : null};
    }
    return {event: 'main', sha, version: readVersion(sha), previousVersion: base.sha ? readVersion(base.sha) : null, base, tags: listTags()};
  }
  let event, tag;
  if (name === 'workflow_dispatch') [event, tag] = ['dispatch', env.DISPATCH_TAG || ''];
  else if (name === 'push' && ref.startsWith('refs/tags/')) [event, tag] = ['tag', ref.slice('refs/tags/'.length)];
  else throw Error(`Unsupported release event ${JSON.stringify(name)} on ${JSON.stringify(ref)}`);
  assertTag(tag);
  const resolved = gitStatus(['rev-parse', '--verify', '-q', `refs/tags/${tag}^{commit}`], `resolving ${tag}`);
  if (resolved.status !== 0) throw Error(`Tag ${tag} does not exist or does not point to a commit`);
  const sha = resolved.stdout.trim();
  const onMain = gitStatus(['merge-base', '--is-ancestor', sha, 'origin/main'], `checking whether ${sha} belongs to origin/main`).status === 0;
  return {event, tag, sha, version: readVersion(sha), onMain};
}

function run(env) {
  if (!env.GITHUB_OUTPUT) throw Error('GITHUB_OUTPUT is not set');
  const inputs = readInputs(env);
  const result = decide(inputs);
  const since = inputs.base ? ` since ${describeBase(inputs.base)}` : '';
  fs.appendFileSync(env.GITHUB_OUTPUT, `release=${result.release}\ncreate_tag=${result.createTag}\ntag=${result.tag}\nsha=${result.sha}\n`);
  if (!result.release) console.log(`::notice::VERSION at ${result.sha} is unchanged${since}; nothing to release`);
  else console.log(`Releasing ${result.tag} from ${result.sha}${inputs.base ? ` (VERSION changed${since})` : ''}; ${result.createTag ? 'the tag will be created after validation' : 'the tag already exists at this commit'}`);
}

if (require.main === module) {
  try {
    run(process.env);
  } catch (error) {
    console.log(`::error::${error.message.replace(/%/g, '%25').replace(/\r/g, '%0D').replace(/\n/g, '%0A')}`);
    process.exitCode = 1;
  }
}
module.exports = { decide, chooseBase };
