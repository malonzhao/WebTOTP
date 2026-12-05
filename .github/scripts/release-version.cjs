const fs = require('node:fs');
const cp = require('node:child_process');

const TAG_PATTERN = /^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$/;
const LEVELS = ['none', 'patch', 'minor', 'major'];
const LABELS = new Map(LEVELS.map(level => [`release:${level}`, level]));
const PREFIXES = new Map([['feat', 'minor'], ...['fix', 'refactor', 'build', 'deps', 'dependabot'].map(p => [p, 'patch'])]);
const RETRY_DELAYS = [5000, 10000, 20000];

const stable = name => {
  const m = typeof name === 'string' && TAG_PATTERN.exec(name);
  return m ? m.slice(1).map(BigInt) : null;
};
const compare = (a, b) => a.map((n, i) => (n > b[i]) - (n < b[i])).find(Boolean) || 0;

function assertTag(tag) {
  if (!stable(tag)) throw Error(`Expected a stable vMAJOR.MINOR.PATCH tag; got ${JSON.stringify(tag ?? '')}`);
}

function latestStable(tags) {
  return tags.filter(t => stable(t.name)).reduce((max, t) => !max || compare(stable(t.name), stable(max.name)) > 0 ? t : max, null);
}

function levelOf({number, labels = [], title = '', branch = ''}) {
  const chosen = labels.filter(label => LABELS.has(label));
  if (chosen.length > 1) throw Error(`PR #${number} has conflicting release labels: ${chosen.join(', ')}`);
  if (chosen.length === 1) return LABELS.get(chosen[0]);
  if (title.startsWith('BREAKING')) return 'major';
  const parts = branch.split('/');
  return parts.length > 1 && PREFIXES.get(parts[0]) || 'none';
}

function nextVersion(base, levels) {
  const level = levels.reduce((max, l) => LEVELS.indexOf(l) > LEVELS.indexOf(max) ? l : max, 'none');
  if (level === 'none') return null;
  const [x, y, z] = stable(`v${base}`);
  if (level === 'major') return `${x + 1n}.0.0`;
  if (level === 'minor') return `${x}.${y + 1n}.0`;
  return `${x}.${y}.${z + 1n}`;
}

function mergedPulls(sha, pulls) {
  if (!Array.isArray(pulls)) throw Error(`The pull request lookup for commit ${sha} did not return a list`);
  return pulls.filter(p => p && p.merged_at && p.base?.ref === 'main' && p.merge_commit_sha === sha).map(p => ({
    number: p.number,
    title: p.title ?? '',
    branch: p.head?.ref ?? '',
    labels: (p.labels ?? []).map(l => typeof l === 'string' ? l : l.name),
    sha,
  }));
}

function attempt(what, fn) {
  try {
    return fn();
  } catch (error) {
    throw Error(`${what} failed: ${error.message}`);
  }
}

function headPulls({sha, subject, lookupPulls, lookupPull, sleep, delays}) {
  const lookup = () => mergedPulls(sha, attempt(`Looking up the pull requests of commit ${sha}`, () => lookupPulls(sha)));
  let prs = lookup();
  const text = subject(sha).trim();
  const m = /\(#([1-9][0-9]*)\)$/.exec(text) || /^Merge pull request #([1-9][0-9]*) from /.exec(text);
  if (prs.length || !m) return prs;
  for (const delay of delays) {
    sleep(delay);
    prs = lookup();
    if (prs.length) return prs;
  }
  const number = Number(m[1]);
  prs = mergedPulls(sha, [attempt(`Looking up PR #${number}`, () => lookupPull(number))]);
  if (!prs.length) throw Error(`Commit ${sha} names PR #${number}, but PR #${number} is not merged into main as that commit, and no merged PR is associated with it`);
  return prs;
}

function planMain({sha, tags, isAncestor, contains = () => false, listCommits, lookupPulls, lookupPull, subject, hasRelease, sleep = () => {}, delays = RETRY_DELAYS}) {
  const base = latestStable(tags.filter(t => stable(t.name) && t.commit !== false && isAncestor(t.sha)));
  if (base && base.sha === sha) return {base, prs: [], result: decide({event: 'main', sha, base, tags})};
  const prs = listCommits(base ? base.sha : null).flatMap(commit => commit === sha
    ? headPulls({sha, subject, lookupPulls, lookupPull, sleep, delays})
    : mergedPulls(commit, attempt(`Looking up the pull requests of commit ${commit}`, () => lookupPulls(commit))));
  const version = nextVersion(base ? base.name.slice(1) : '0.0.0', prs.map(levelOf));
  const coveredBy = version && latestStable(tags.filter(t => stable(t.name) && t.commit !== false && t.sha !== sha
    && compare(stable(t.name), stable(`v${version}`)) >= 0 && contains(t.sha)));
  if (coveredBy) return {base, prs, coveredBy, result: {release: false, createTag: false, tag: '', sha}};
  if (base && !attempt(`Looking up the GitHub Release of ${base.name}`, () => hasRelease(base.name)))
    throw Error(`The base tag ${base.name} (${base.sha}) has no GitHub Release; publish it with a workflow_dispatch of the Release workflow (tag=${base.name}), then re-run this run in full`);
  return {base, prs, result: decide({event: 'main', sha, base, tags, prs})};
}

function decide({event, sha, base = null, tag = '', tags = [], prs = [], onMain = false}) {
  if (event === 'main') {
    if (base && base.sha === sha) return {release: true, createTag: false, tag: base.name, sha};
    const version = nextVersion(base ? base.name.slice(1) : '0.0.0', prs.map(levelOf));
    if (!version) return {release: false, createTag: false, tag: '', sha};
    const name = `v${version}`;
    const existing = tags.find(t => t.name === name);
    if (existing && existing.sha !== sha) throw Error(`${name} already exists on another commit (${existing.sha})`);
    return {release: true, createTag: !existing, tag: name, sha};
  }
  if (event === 'tag' || event === 'dispatch') {
    assertTag(tag);
    if (event === 'dispatch' && !tags.some(t => t.name === tag)) throw Error(`Tag ${tag} does not exist`);
    if (!onMain) throw Error(`Release commit ${sha} must belong to main`);
    if (event === 'tag') {
      const latest = latestStable(tags.filter(t => t.name !== tag));
      if (latest && compare(stable(tag), stable(latest.name)) <= 0) throw Error(`${tag} is not higher than the latest release ${latest.name}`);
    }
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

function listTags() {
  const format = '%(refname:strip=2)%00%(objecttype)%00%(objectname)%00%(*objecttype)%00%(*objectname)';
  return gitOut(['for-each-ref', `--format=${format}`, 'refs/tags']).split('\n').filter(Boolean).map(line => {
    const [name, type, id, peeledType, peeledId] = line.split('\0');
    if (type === 'commit') return {name, sha: id, commit: true};
    if (peeledType === 'commit') return {name, sha: peeledId, commit: true};
    const r = gitStatus(['rev-parse', '--verify', '-q', `${id}^{commit}`], `peeling tag ${name}`);
    return r.status === 0 ? {name, sha: r.stdout.trim(), commit: true} : {name, sha: id, commit: false};
  });
}

function gh(path) {
  const r = cp.spawnSync('gh', ['api', '-H', 'Accept: application/vnd.github+json', path], {encoding: 'utf8', maxBuffer: 64 * 1024 * 1024});
  if (r.error) throw Error(`gh api ${path} could not run: ${r.error.message}`);
  return r;
}

function ghJson(path) {
  const r = gh(path);
  if (r.status !== 0) throw Error(`gh api ${path} exited with ${r.status}: ${r.stderr.trim()}`);
  try {
    return JSON.parse(r.stdout);
  } catch (error) {
    throw Error(`gh api ${path} returned invalid JSON: ${error.message}`);
  }
}

function sleepMs(ms) {
  if (ms > 0) Atomics.wait(new Int32Array(new SharedArrayBuffer(4)), 0, 0, ms);
}

function retryDelays(raw) {
  if (raw === undefined || raw === '') return RETRY_DELAYS;
  const delays = raw.split(',').map(Number);
  if (delays.some(d => !Number.isInteger(d) || d < 0)) throw Error(`RELEASE_PR_RETRY_DELAYS must be comma-separated milliseconds; got ${JSON.stringify(raw)}`);
  return delays;
}

function readMain(env) {
  if (!env.GITHUB_SHA) throw Error('GITHUB_SHA is not set');
  if (!env.GITHUB_REPOSITORY) throw Error('GITHUB_REPOSITORY is not set');
  if (gitOut(['rev-parse', '--is-shallow-repository']).trim() === 'true') throw Error('The checkout is shallow; the release check needs fetch-depth 0');
  const sha = gitOut(['rev-parse', '--verify', `${env.GITHUB_SHA}^{commit}`]).trim();
  const repo = env.GITHUB_REPOSITORY;
  return planMain({
    sha,
    tags: listTags(),
    isAncestor: commit => gitStatus(['merge-base', '--is-ancestor', commit, sha], `checking whether ${commit} is in the history of ${sha}`).status === 0,
    contains: commit => gitStatus(['merge-base', '--is-ancestor', sha, commit], `checking whether ${commit} contains ${sha}`).status === 0,
    listCommits: base => gitOut(['rev-list', '--first-parent', base ? `${base}..${sha}` : sha]).split('\n').filter(Boolean).reverse(),
    lookupPulls: commit => ghJson(`repos/${repo}/commits/${commit}/pulls`),
    lookupPull: number => ghJson(`repos/${repo}/pulls/${number}`),
    subject: commit => gitOut(['log', '-1', '--format=%s', commit]),
    hasRelease: tag => {
      const path = `repos/${repo}/releases/tags/${tag}`;
      const r = gh(path);
      if (r.status === 0) return true;
      if (/\bHTTP 404\b/.test(r.stderr)) return false;
      throw Error(`gh api ${path} exited with ${r.status}: ${r.stderr.trim()}`);
    },
    sleep: sleepMs,
    delays: retryDelays(env.RELEASE_PR_RETRY_DELAYS),
  });
}

function readRef(env) {
  const name = env.GITHUB_EVENT_NAME || '';
  const ref = env.GITHUB_REF || '';
  let event, tag;
  if (name === 'workflow_dispatch') [event, tag] = ['dispatch', env.DISPATCH_TAG || ''];
  else if (name === 'push' && ref.startsWith('refs/tags/')) [event, tag] = ['tag', ref.slice('refs/tags/'.length)];
  else throw Error(`Unsupported release event ${JSON.stringify(name)} on ${JSON.stringify(ref)}`);
  assertTag(tag);
  const resolved = gitStatus(['rev-parse', '--verify', '-q', `refs/tags/${tag}^{commit}`], `resolving ${tag}`);
  if (resolved.status !== 0) throw Error(`Tag ${tag} does not exist or does not point to a commit`);
  const sha = resolved.stdout.trim();
  const onMain = gitStatus(['merge-base', '--is-ancestor', sha, 'origin/main'], `checking whether ${sha} belongs to origin/main`).status === 0;
  return decide({event, tag, sha, tags: listTags(), onMain});
}

function covered({coveredBy, result}) {
  return `${result.sha} is already covered by ${coveredBy.name}; nothing to release`;
}

function summarize({base, prs, coveredBy, result}) {
  const cell = value => String(value).replace(/\|/g, '\\|').replace(/\n/g, ' ');
  const rows = prs.map(p => `| #${p.number} | ${cell(p.title)} | \`${cell(p.branch)}\` | ${cell(p.labels.join(', ') || '-')} | ${levelOf(p)} |`);
  const decision = coveredBy ? covered({coveredBy, result}) : !result.release ? 'nothing to release' : result.createTag ? `release ${result.tag}` : `continue with the existing ${result.tag}`;
  return [
    '## Release decision',
    '',
    `Base: ${base ? `${base.name} (${base.sha})` : 'no stable tag in the pushed history (0.0.0)'}; commit: ${result.sha}`,
    '',
    ...(rows.length ? ['| PR | Title | Branch | Labels | Level |', '| --- | --- | --- | --- | --- |', ...rows] : ['No merged PR since the base.']),
    '',
    `Decision: ${decision}`,
    '',
  ].join('\n');
}

function run(env) {
  if (!env.GITHUB_OUTPUT) throw Error('GITHUB_OUTPUT is not set');
  const onMain = env.GITHUB_EVENT_NAME === 'push' && env.GITHUB_REF === 'refs/heads/main';
  const plan = onMain ? readMain(env) : {result: readRef(env)};
  const {result} = plan;
  fs.appendFileSync(env.GITHUB_OUTPUT, `release=${result.release}\ncreate_tag=${result.createTag}\ntag=${result.tag}\nsha=${result.sha}\n`);
  if (onMain && env.GITHUB_STEP_SUMMARY) fs.appendFileSync(env.GITHUB_STEP_SUMMARY, summarize(plan));
  const base = plan.base ? plan.base.name : 'the first commit';
  if (plan.coveredBy) console.log(`::notice::${covered(plan)}`);
  else if (!result.release) console.log(`::notice::No PR merged since ${base} implies a version bump; nothing to release`);
  else console.log(`Releasing ${result.tag} from ${result.sha}; ${result.createTag ? `computed from ${plan.prs.length} PR(s) merged since ${base}, the tag will be created after validation` : 'the tag already exists at this commit'}`);
}

if (require.main === module) {
  try {
    run(process.env);
  } catch (error) {
    console.log(`::error::${error.message.replace(/%/g, '%25').replace(/\r/g, '%0D').replace(/\n/g, '%0A')}`);
    process.exitCode = 1;
  }
}
module.exports = { decide, levelOf, nextVersion, planMain, mergedPulls, summarize };
