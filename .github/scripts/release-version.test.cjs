const {test} = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const cp = require('node:child_process');
const {decide, levelOf, nextVersion, planMain, mergedPulls, summarize} = require('./release-version.cjs');
const A = 'a'.repeat(40), B = 'b'.repeat(40), C = 'c'.repeat(40), D = 'd'.repeat(40);
const pull = (number, sha, branch, {title = `PR ${number}`, labels = [], base = 'main', merged = true} = {}) => ({
  number, title, head: {ref: branch}, base: {ref: base}, labels: labels.map(name => ({name})),
  merged_at: merged ? '2026-12-01T00:00:00Z' : null, merge_commit_sha: sha,
});
const answer = value => { if (value instanceof Error) throw value; return typeof value === 'function' ? value() : value; };
const plan = ({tags = [], commits = [], pulls = {}, sha = C, ancestors = null, containers = [], released = null, subjects = {}, single = {}, delays = [5, 10, 20], log = {}}) => {
  Object.assign(log, {listed: [], pulls: [], single: [], releases: [], slept: []});
  return planMain({
    sha, tags, delays,
    isAncestor: s => ancestors ? ancestors.includes(s) : true,
    contains: s => containers.includes(s),
    listCommits: base => { log.listed.push(base); return commits; },
    lookupPulls: commit => { log.pulls.push(commit); return answer(pulls[commit] ?? []); },
    lookupPull: number => { log.single.push(number); return answer(single[number] ?? Error('HTTP 404')); },
    subject: commit => subjects[commit] ?? 'Commit',
    hasRelease: tag => { log.releases.push(tag); return answer(released instanceof Error ? released : released ? released.includes(tag) : true); },
    sleep: ms => log.slept.push(ms),
  });
};
const pushed = (tag, {tags = [{name: tag, sha: C}], onMain = true, event = 'tag'} = {}) => decide({event, tag, sha: C, tags, onMain});

test('feat branch is minor', () => assert.equal(levelOf({number: 1, branch: 'feat/edit-notes'}), 'minor'));
for (const branch of ['fix/countdown-drift', 'refactor/store', 'build/go', 'deps/vite', 'dependabot/npm_and_yarn/web/vite-7.1.0'])
  test(`${branch} is patch`, () => assert.equal(levelOf({number: 1, branch}), 'patch'));
for (const branch of ['doc/clarify-setup', 'docs/readme', 'test/e2e', 'chore/prepare-v2.0.0', 'ci/cache', 'feature/x', 'feat', 'main', ''])
  test(`${JSON.stringify(branch)} is none`, () => assert.equal(levelOf({number: 1, branch}), 'none'));
test('breaking fix is major', () => assert.equal(levelOf({number: 1, branch: 'fix/validate-secrets', title: 'BREAKING (API): Validate binding secrets'}), 'major'));
test('breaking title on a doc branch is major', () => assert.equal(levelOf({number: 1, branch: 'doc/x', title: 'BREAKING: drop docs'}), 'major'));
test('breaking title is case sensitive', () => assert.equal(levelOf({number: 1, branch: 'doc/x', title: 'Breaking: drop docs'}), 'none'));
test('label overrides the branch', () => assert.equal(levelOf({number: 1, branch: 'feat/new-dialog', labels: ['release:none']}), 'none'));
test('label overrides a breaking title', () => assert.equal(levelOf({number: 1, branch: 'fix/x', title: 'BREAKING (API): Drop a field', labels: ['release:minor']}), 'minor'));
test('label raises a doc branch', () => assert.equal(levelOf({number: 1, branch: 'doc/x', labels: ['bug', 'release:major']}), 'major'));
test('unrelated labels are ignored', () => assert.equal(levelOf({number: 1, branch: 'fix/x', labels: ['bug', 'release:later']}), 'patch'));
test('conflicting labels name the PR and the labels', () => assert.throws(() => levelOf({number: 42, branch: 'feat/x', labels: ['release:minor', 'release:none']}), {message: 'PR #42 has conflicting release labels: release:minor, release:none'}));

test('major bumps the major part', () => assert.equal(nextVersion('2.1.1', ['patch', 'major', 'minor']), '3.0.0'));
test('minor bumps the minor part', () => assert.equal(nextVersion('2.1.1', ['patch', 'minor', 'none']), '2.2.0'));
test('patch bumps the patch part', () => assert.equal(nextVersion('2.1.0', ['patch']), '2.1.1'));
test('only none releases nothing', () => assert.equal(nextVersion('2.1.1', ['none', 'none']), null));
test('no levels release nothing', () => assert.equal(nextVersion('2.1.1', []), null));
test('base 0.0.0 gives 0.1.0 for minor', () => assert.equal(nextVersion('0.0.0', ['minor']), '0.1.0'));
test('large numbers are bumped exactly', () => assert.equal(nextVersion('9007199254740993.0.0', ['major']), '9007199254740994.0.0'));

test('only PRs merged into main by that commit count', () => assert.deepEqual(mergedPulls(A, [
  pull(1, A, 'fix/a'), pull(2, A, 'feat/b', {merged: false}), pull(3, A, 'feat/c', {base: 'release'}), pull(4, B, 'feat/d'),
]), [{number: 1, title: 'PR 1', branch: 'fix/a', labels: [], sha: A}]));

const v211 = [{name: 'v2.1.1', sha: A}, {name: 'v2.1.0', sha: D}, {name: 'v3.0.0-rc.1', sha: D}];
test('mixed PRs since the latest tag take the highest level', () => {
  const log = {};
  const {result, prs} = plan({tags: v211, commits: [B, C], pulls: {[B]: [pull(10, B, 'fix/a')], [C]: [pull(11, C, 'feat/b')]}, log});
  assert.deepEqual(result, {release: true, createTag: true, tag: 'v2.2.0', sha: C});
  assert.deepEqual(prs.map(p => p.number), [10, 11]);
  assert.deepEqual(log.listed, [A]);
  assert.deepEqual(log.releases, ['v2.1.1']);
});
test('feature PR after v2.0.0 publishes v2.1.0', () => assert.deepEqual(plan({tags: [{name: 'v2.0.0', sha: A}], commits: [C], pulls: {[C]: [pull(1, C, 'feat/edit-notes')]}}).result, {release: true, createTag: true, tag: 'v2.1.0', sha: C}));
test('documentation PR releases nothing', () => assert.deepEqual(plan({tags: v211, commits: [C], pulls: {[C]: [pull(1, C, 'doc/clarify-setup')]}}).result, {release: false, createTag: false, tag: '', sha: C}));
test('commit pushed without a PR releases nothing without retrying', () => {
  const log = {};
  assert.deepEqual(plan({tags: v211, commits: [C], log}).result, {release: false, createTag: false, tag: '', sha: C});
  assert.deepEqual([log.pulls, log.slept, log.single], [[C], [], []]);
});
test('commit without a PR does not raise the level', () => assert.equal(plan({tags: v211, commits: [B, C], pulls: {[B]: [pull(1, B, 'fix/a')]}}).result.tag, 'v2.1.2'));
test('conflicting labels fail the run', () => assert.throws(() => plan({tags: v211, commits: [C], pulls: {[C]: [pull(7, C, 'feat/x', {labels: ['release:minor', 'release:none']})]}}), /PR #7 has conflicting release labels: release:minor, release:none/));
test('pull request lookup failure fails the run naming the lookup', () => assert.throws(() => plan({tags: v211, commits: [B, C], pulls: {[B]: Error('HTTP 502'), [C]: [pull(11, C, 'feat/b')]}}), {message: `Looking up the pull requests of commit ${B} failed: HTTP 502`}));
test('a lookup that is not a list fails the run', () => assert.throws(() => plan({tags: v211, commits: [C], pulls: {[C]: {message: 'Not Found'}}}), /did not return a list/));
test('re-run after the tag was created continues with it without lookups', () => {
  const tags = [{name: 'v2.1.1', sha: A}, {name: 'v2.2.0', sha: C}];
  const r = planMain({sha: C, tags, isAncestor: () => true, listCommits: () => assert.fail('no commits listed'), lookupPulls: () => assert.fail('no lookup'), hasRelease: () => assert.fail('no release lookup')});
  assert.deepEqual(r.result, {release: true, createTag: false, tag: 'v2.2.0', sha: C});
});
test('without a stable tag the base is 0.0.0, all commits are listed, and no release is checked', () => {
  const log = {};
  const {result} = plan({tags: [{name: 'v1.0.0-rc.1', sha: A}], commits: [B, C], pulls: {[C]: [pull(1, C, 'feat/a')]}, released: [], log});
  assert.deepEqual(result, {release: true, createTag: true, tag: 'v0.1.0', sha: C});
  assert.deepEqual([log.listed, log.releases], [[null], []]);
});
test('ordering of tags compares numbers, not strings', () => assert.equal(plan({tags: [{name: 'v1.9.0', sha: A}, {name: 'v1.10.0', sha: B}], commits: [C], pulls: {[C]: [pull(1, C, 'fix/a')]}}).result.tag, 'v1.10.1'));

test('stable tag outside the pushed history is not the base', () => {
  const log = {};
  const {result, base} = plan({tags: [{name: 'v2.1.1', sha: A}, {name: 'v2.3.0', sha: D}], ancestors: [A, C], commits: [C], pulls: {[C]: [pull(1, C, 'fix/a')]}, log});
  assert.equal(base.name, 'v2.1.1');
  assert.deepEqual(result, {release: true, createTag: true, tag: 'v2.1.2', sha: C});
  assert.deepEqual(log.listed, [A]);
});
test('tag that does not point at a commit is not the base', () => assert.equal(plan({tags: [{name: 'v2.1.1', sha: A}, {name: 'v9.0.0', sha: D, commit: false}], commits: [C], pulls: {[C]: [pull(1, C, 'fix/a')]}}).result.tag, 'v2.1.2'));
test('computed tag already existing elsewhere fails', () => assert.throws(() => plan({tags: [{name: 'v2.1.1', sha: A}, {name: 'v2.2.0', sha: D}], ancestors: [A, C], commits: [C], pulls: {[C]: [pull(1, C, 'feat/a')]}}), {message: `v2.2.0 already exists on another commit (${D})`}));
test('base tag without a GitHub Release fails naming the dispatch', () => assert.throws(() => plan({tags: [{name: 'v2.1.1', sha: A}, {name: 'v2.2.0', sha: B}], commits: [C], pulls: {[C]: [pull(1, C, 'doc/a')]}, released: ['v2.1.1']}), {message: `The base tag v2.2.0 (${B}) has no GitHub Release; publish it with a workflow_dispatch of the Release workflow (tag=v2.2.0), then re-run this run in full`}));
test('base release lookup failure fails the run', () => assert.throws(() => plan({tags: v211, commits: [C], released: Error('HTTP 500')}), {message: 'Looking up the GitHub Release of v2.1.1 failed: HTTP 500'}));

test('merge commit linked to its PR after a retry uses that PR', () => {
  const log = {};
  let calls = 0;
  const {result} = plan({tags: v211, commits: [C], subjects: {[C]: 'Add b (#11)'}, pulls: {[C]: () => ++calls < 3 ? [] : [pull(11, C, 'feat/b')]}, log});
  assert.equal(result.tag, 'v2.2.0');
  assert.deepEqual([log.pulls.length, log.slept, log.single], [3, [5, 10], []]);
});
test('merge commit never linked falls back to the named PR', () => {
  const log = {};
  const {result, prs} = plan({tags: v211, commits: [C], subjects: {[C]: 'Add b (#11)'}, single: {11: pull(11, C, 'feat/b')}, log});
  assert.equal(result.tag, 'v2.2.0');
  assert.deepEqual(prs.map(p => p.number), [11]);
  assert.deepEqual([log.pulls.length, log.slept, log.single], [4, [5, 10, 20], [11]]);
});
test('named PR merged as another commit fails', () => assert.throws(() => plan({tags: v211, commits: [C], subjects: {[C]: 'Add b (#11)'}, single: {11: pull(11, B, 'feat/b')}}), {message: `Commit ${C} names PR #11, but PR #11 is not merged into main as that commit, and no merged PR is associated with it`}));
test('named PR that is not merged fails', () => assert.throws(() => plan({tags: v211, commits: [C], subjects: {[C]: 'Add b (#11)'}, single: {11: pull(11, C, 'feat/b', {merged: false})}}), /names PR #11, but PR #11 is not merged/));
test('named PR lookup failure fails the run', () => assert.throws(() => plan({tags: v211, commits: [C], subjects: {[C]: 'Add b (#11)'}}), {message: 'Looking up PR #11 failed: HTTP 404'}));
test('merge commit subject falls back to the named PR', () => {
  const log = {};
  const {prs} = plan({tags: v211, commits: [C], subjects: {[C]: 'Merge pull request #12 from acme/feat/b'}, single: {12: pull(12, C, 'feat/b')}, log});
  assert.deepEqual(prs.map(p => p.number), [12]);
  assert.deepEqual([log.pulls.length, log.single], [4, [12]]);
});
test('merge commit subject naming an unconfirmed PR fails', () => assert.throws(() => plan({tags: v211, commits: [C], subjects: {[C]: 'Merge pull request #12 from acme/feat/b'}, single: {12: pull(12, C, 'feat/b', {base: 'dev'})}}), /names PR #12, but PR #12 is not merged/));
test('merge pull request text elsewhere in the subject is not a PR reference', () => {
  const log = {};
  assert.equal(plan({tags: v211, commits: [C], subjects: {[C]: 'Revert "Merge pull request #12 from acme/feat/b"'}, log}).result.release, false);
  assert.deepEqual([log.pulls.length, log.single], [1, []]);
});
test('older commits naming a PR are looked up once', () => {
  const log = {};
  assert.equal(plan({tags: v211, commits: [B, C], subjects: {[B]: 'Old (#3)'}, pulls: {[C]: [pull(4, C, 'fix/a')]}, log}).result.tag, 'v2.1.2');
  assert.deepEqual([log.pulls, log.single], [[B, C], []]);
});

const stale = {tags: [{name: 'v2.0.0', sha: A}, {name: 'v2.1.0', sha: D}], ancestors: [A, C], containers: [D], commits: [C]};
test('re-run of a stale merge already covered by a later release publishes nothing', () => {
  const log = {};
  const p = plan({...stale, pulls: {[C]: [pull(1, C, 'fix/a')]}, released: [], log});
  assert.deepEqual(p.result, {release: false, createTag: false, tag: '', sha: C});
  assert.equal(p.coveredBy.name, 'v2.1.0');
  assert.deepEqual(log.releases, []);
  assert.match(summarize(p), new RegExp(`Decision: ${C} is already covered by v2\\.1\\.0; nothing to release`));
});
test('a covering tag equal to the computed version publishes nothing instead of colliding', () => assert.equal(plan({...stale, pulls: {[C]: [pull(1, C, 'feat/a')]}}).coveredBy.name, 'v2.1.0'));
test('a lower tag containing the commit does not cover a higher computed version', () => assert.deepEqual(plan({...stale, pulls: {[C]: [pull(1, C, 'fix/a', {title: 'BREAKING: x'})]}}).result, {release: true, createTag: true, tag: 'v3.0.0', sha: C}));
test('a tag not containing the commit does not cover it', () => assert.throws(() => plan({...stale, containers: [], pulls: {[C]: [pull(1, C, 'feat/a')]}}), /v2\.1\.0 already exists on another commit/));
test('summary lists each PR and the decision', () => {
  const p = plan({tags: v211, commits: [B, C], pulls: {[B]: [pull(10, B, 'fix/a', {title: 'Fix | pipes'})], [C]: [pull(11, C, 'feat/b', {labels: ['release:minor']})]}});
  const text = summarize(p);
  assert.match(text, /Base: v2\.1\.1/);
  assert.match(text, /\| #10 \| Fix \\\| pipes \| `fix\/a` \| - \| patch \|/);
  assert.match(text, /\| #11 \| PR 11 \| `feat\/b` \| release:minor \| minor \|/);
  assert.match(text, /Decision: release v2\.2\.0/);
});

const released = [{name: 'v2.1.1', sha: A}];
test('recovery tag on main higher than every release is accepted', () => assert.deepEqual(pushed('v2.2.0', {tags: [...released, {name: 'v2.2.0', sha: C}]}), {release: true, createTag: false, tag: 'v2.2.0', sha: C}));
test('tag not higher than the latest release is rejected', () => assert.throws(() => pushed('v2.1.5', {tags: [{name: 'v2.2.0', sha: A}, {name: 'v2.1.5', sha: C}]}), {message: 'v2.1.5 is not higher than the latest release v2.2.0'}));
test('tag ordering ignores non-stable tags', () => assert.equal(pushed('v2.2.0', {tags: [...released, {name: 'v9.0.0-rc.1', sha: B}, {name: 'v2.2.0', sha: C}]}).release, true));
test('first stable tag is accepted', () => assert.equal(pushed('v0.1.0').tag, 'v0.1.0'));
test('tag outside main is rejected', () => assert.throws(() => pushed('v2.3.0', {onMain: false}), {message: `Release commit ${C} must belong to main`}));
test('dispatch of an existing older tag on main is accepted', () => assert.deepEqual(pushed('v1.1.0', {tags: [{name: 'v1.1.0', sha: C}, {name: 'v2.0.0', sha: A}], event: 'dispatch'}), {release: true, createTag: false, tag: 'v1.1.0', sha: C}));
test('dispatch of a missing tag is rejected', () => assert.throws(() => pushed('v9.9.9', {tags: released, event: 'dispatch'}), {message: 'Tag v9.9.9 does not exist'}));
test('dispatch outside main is rejected', () => assert.throws(() => pushed('v2.1.1', {tags: released, onMain: false, event: 'dispatch'}), /must belong to main/));
for (const tag of ['v1.3.0-rc.1', '1.3.0', 'v1.3', 'v01.3.0', 'main', ''])
  test(`non-stable tag ${JSON.stringify(tag)} is rejected`, () => assert.throws(() => pushed(tag), {message: `Expected a stable vMAJOR.MINOR.PATCH tag; got ${JSON.stringify(tag)}`}));
test('non-stable dispatch tag is rejected', () => assert.throws(() => pushed('v1.3.0-rc.1', {event: 'dispatch'}), /Expected a stable vMAJOR\.MINOR\.PATCH tag/));
test('unknown event is rejected', () => assert.throws(() => decide({event: 'pull_request', sha: C}), /Unsupported release event/));

const SCRIPT = path.join(__dirname, 'release-version.cjs');
const FAKE_GH = `#!/usr/bin/env node
const fs = require('node:fs');
const route = process.argv[process.argv.length - 1];
fs.appendFileSync(process.env.FAKE_GH_LOG, route + '\\n');
const routes = JSON.parse(fs.readFileSync(process.env.FAKE_GH_ROUTES, 'utf8'));
const queue = routes[route];
if (!queue || !queue.length) { process.stderr.write('gh: Not Found (HTTP 404)\\n'); process.exit(1); }
const reply = queue.length > 1 ? queue.shift() : queue[0];
fs.writeFileSync(process.env.FAKE_GH_ROUTES, JSON.stringify(routes));
if (reply.status) { process.stderr.write(reply.stderr + '\\n'); process.exit(reply.status); }
process.stdout.write(JSON.stringify(reply.body));
`;
const GIT_ENV = {
  GIT_CONFIG_GLOBAL: '/dev/null', GIT_CONFIG_NOSYSTEM: '1',
  GIT_AUTHOR_NAME: 'Test', GIT_AUTHOR_EMAIL: 'test@example.com', GIT_COMMITTER_NAME: 'Test', GIT_COMMITTER_EMAIL: 'test@example.com',
};

function fixture(t) {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'release-version-'));
  t.after(() => fs.rmSync(root, {recursive: true, force: true}));
  const repo = path.join(root, 'repo'), bin = path.join(root, 'bin');
  fs.mkdirSync(repo);
  fs.mkdirSync(bin);
  fs.writeFileSync(path.join(bin, 'gh'), FAKE_GH, {mode: 0o755});
  const git = (...args) => cp.execFileSync('git', args, {cwd: repo, env: {...process.env, ...GIT_ENV}, encoding: 'utf8'}).trim();
  git('init', '-q', '-b', 'main');
  const commit = subject => { git('commit', '-q', '--allow-empty', '-m', subject); return git('rev-parse', 'HEAD'); };
  const c0 = commit('Initial release');
  git('tag', '-a', 'v2.1.1', '-m', 'v2.1.1');
  const c1 = commit('Fix a (#10)');
  const c2 = commit('Add b (#11)');
  git('update-ref', 'refs/remotes/origin/main', c2);
  const run = (env, routes = {}) => {
    const files = {out: path.join(root, 'output'), summary: path.join(root, 'summary'), routes: path.join(root, 'routes.json'), log: path.join(root, 'gh.log')};
    for (const file of [files.out, files.summary, files.log]) fs.writeFileSync(file, '');
    fs.writeFileSync(files.routes, JSON.stringify(Object.fromEntries(Object.entries(routes).map(([k, v]) => [`repos/acme/app/${k}`, v]))));
    const r = cp.spawnSync(process.execPath, [SCRIPT], {cwd: repo, encoding: 'utf8', env: {
      ...process.env, ...GIT_ENV, PATH: `${bin}${path.delimiter}${process.env.PATH}`,
      GITHUB_OUTPUT: files.out, GITHUB_STEP_SUMMARY: files.summary, GITHUB_REPOSITORY: 'acme/app', GH_TOKEN: 'test-token',
      FAKE_GH_ROUTES: files.routes, FAKE_GH_LOG: files.log, RELEASE_PR_RETRY_DELAYS: '0,0,0', ...env,
    }});
    const read = file => fs.readFileSync(file, 'utf8');
    return {status: r.status, stdout: r.stdout, output: read(files.out), summary: read(files.summary), calls: read(files.log).split('\n').filter(Boolean).map(c => c.replace('repos/acme/app/', ''))};
  };
  return {git, run, c0, c1, c2};
}
const mainPush = sha => ({GITHUB_EVENT_NAME: 'push', GITHUB_REF: 'refs/heads/main', GITHUB_SHA: sha});
const ok = body => [{body}];

test('integration: main push with fix and feat PRs releases v2.2.0', t => {
  const {run, c1, c2} = fixture(t);
  const r = run(mainPush(c2), {'releases/tags/v2.1.1': ok({}), [`commits/${c1}/pulls`]: ok([pull(10, c1, 'fix/a')]), [`commits/${c2}/pulls`]: ok([pull(11, c2, 'feat/b')])});
  assert.equal(r.status, 0, r.stdout);
  assert.equal(r.output, `release=true\ncreate_tag=true\ntag=v2.2.0\nsha=${c2}\n`);
  assert.match(r.summary, /\| #10 \| PR 10 \| `fix\/a` \| - \| patch \|/);
  assert.match(r.summary, /\| #11 \| PR 11 \| `feat\/b` \| - \| minor \|/);
  assert.deepEqual(r.calls, [`commits/${c1}/pulls`, `commits/${c2}/pulls`, 'releases/tags/v2.1.1']);
});
test('integration: base tag without a GitHub Release fails', t => {
  const {run, c1, c2} = fixture(t);
  const r = run(mainPush(c2), {[`commits/${c1}/pulls`]: ok([pull(10, c1, 'fix/a')]), [`commits/${c2}/pulls`]: ok([pull(11, c2, 'feat/b')])});
  assert.equal(r.status, 1);
  assert.match(r.stdout, /^::error::The base tag v2\.1\.1 \([0-9a-f]{40}\) has no GitHub Release; publish it with a workflow_dispatch of the Release workflow \(tag=v2\.1\.1\)/);
  assert.equal(r.output, '');
  assert.deepEqual(r.calls, [`commits/${c1}/pulls`, `commits/${c2}/pulls`, 'releases/tags/v2.1.1']);
});
test('integration: full re-run of a stale merge covered by a later release publishes nothing', t => {
  const {git, run, c1, c2} = fixture(t);
  git('tag', '-a', 'v2.2.0', '-m', 'v2.2.0', c2);
  const r = run(mainPush(c1), {[`commits/${c1}/pulls`]: ok([pull(10, c1, 'fix/a')])});
  assert.equal(r.status, 0, r.stdout);
  assert.equal(r.output, `release=false\ncreate_tag=false\ntag=\nsha=${c1}\n`);
  assert.match(r.stdout, new RegExp(`^::notice::${c1} is already covered by v2\\.2\\.0; nothing to release`));
  assert.match(r.summary, /Base: v2\.1\.1 .*\n[\s\S]*\| #10 \| PR 10 \| `fix\/a` \| - \| patch \|[\s\S]*is already covered by v2\.2\.0/);
  assert.deepEqual(r.calls, [`commits/${c1}/pulls`]);
});
test('integration: merge commit not yet linked falls back to the PR named in its subject', t => {
  const {run, c1, c2} = fixture(t);
  const r = run(mainPush(c2), {'releases/tags/v2.1.1': ok({}), [`commits/${c1}/pulls`]: ok([]), [`commits/${c2}/pulls`]: ok([]), 'pulls/11': ok(pull(11, c2, 'feat/b'))});
  assert.equal(r.status, 0, r.stdout);
  assert.equal(r.output, `release=true\ncreate_tag=true\ntag=v2.2.0\nsha=${c2}\n`);
  assert.deepEqual(r.calls.filter(c => c === `commits/${c2}/pulls`).length, 4);
  assert.deepEqual(r.calls.slice(-2), ['pulls/11', 'releases/tags/v2.1.1']);
});
test('integration: tag push of a recovery tag on main', t => {
  const {git, run, c2} = fixture(t);
  git('tag', 'v2.2.0', c2);
  const r = run({GITHUB_EVENT_NAME: 'push', GITHUB_REF: 'refs/tags/v2.2.0'});
  assert.equal(r.status, 0, r.stdout);
  assert.equal(r.output, `release=true\ncreate_tag=false\ntag=v2.2.0\nsha=${c2}\n`);
  assert.deepEqual(r.calls, []);
});
test('integration: dispatch of an existing annotated tag', t => {
  const {run, c0} = fixture(t);
  const r = run({GITHUB_EVENT_NAME: 'workflow_dispatch', GITHUB_REF: 'refs/heads/main', DISPATCH_TAG: 'v2.1.1'});
  assert.equal(r.status, 0, r.stdout);
  assert.equal(r.output, `release=true\ncreate_tag=false\ntag=v2.1.1\nsha=${c0}\n`);
  assert.equal(r.summary, '');
});
