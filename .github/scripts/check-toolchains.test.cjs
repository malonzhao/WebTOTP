const {test} = require('node:test');
const assert = require('node:assert/strict');
const {check} = require('./check-toolchains.cjs');
const D = 'a'.repeat(64);
const goMod = (line = 'toolchain go1.27.4') => `module example.com/x\n\ngo 1.27.0\n\n${line}\n\nrequire example.com/y v1.0.0\n`;
const docker = (go = `golang:1.27.4-alpine@sha256:${D}`, node = `node:22.23.5-alpine@sha256:${D}`) =>
  [node && `FROM ${node} AS web`, 'RUN npm ci', go && `FROM ${go} AS build`, 'RUN go build', `FROM gcr.io/distroless/static-debian12:latest@sha256:${D}`].filter(Boolean).join('\n');
const run = (o = {}) => check({goMod: goMod(), nvmrc: '22.23.5\n', dockerfile: docker(), ...o});
test('matching versions pass',()=>assert.deepEqual(run(),[]));
test('v-prefixed .nvmrc with surrounding whitespace passes',()=>assert.deepEqual(run({nvmrc:' v22.23.5 \n'}),[]));
test('platform prefix and lowercase from pass',()=>assert.deepEqual(run({dockerfile:docker().replace('FROM golang','from --platform=$BUILDPLATFORM golang')}),[]));
test('Go mismatch names both versions',()=>assert.deepEqual(run({goMod:goMod('toolchain go1.27.3')}),['Go version mismatch: docker/Dockerfile golang stage uses 1.27.4, go.mod toolchain declares 1.27.3']));
test('Node mismatch names both versions',()=>assert.deepEqual(run({nvmrc:'22.23.4\n'}),['Node version mismatch: docker/Dockerfile node stage uses 22.23.5, web/.nvmrc declares 22.23.4']));
test('missing toolchain line fails',()=>assert.deepEqual(run({goMod:goMod('')}),['go.mod must declare "toolchain goX.Y.Z"']));
test('inexact toolchain fails',()=>assert.deepEqual(run({goMod:goMod('toolchain go1.27')}),['go.mod toolchain must be an exact goX.Y.Z; found go1.27']));
test('empty .nvmrc fails',()=>assert.deepEqual(run({nvmrc:''}),['web/.nvmrc must hold an exact X.Y.Z Node version; found ""']));
for (const nvmrc of ['22', 'lts/*', '22.23', 'node 22.23.5'])
  test(`.nvmrc ${JSON.stringify(nvmrc)} fails`,()=>assert.deepEqual(run({nvmrc}),[`web/.nvmrc must hold an exact X.Y.Z Node version; found ${JSON.stringify(nvmrc)}`]));
test('floating golang tag fails',()=>assert.deepEqual(run({dockerfile:docker('golang:1.27-alpine')}),['docker/Dockerfile golang tag must start with an exact X.Y.Z; found "1.27-alpine"']));
test('floating node tag fails',()=>assert.deepEqual(run({dockerfile:docker(undefined,'node:22-alpine')}),['docker/Dockerfile node tag must start with an exact X.Y.Z; found "22-alpine"']));
test('missing node stage fails',()=>assert.deepEqual(run({dockerfile:docker(undefined,'')}),['docker/Dockerfile must have exactly one FROM node:<X.Y.Z>-... stage; found 0']));
test('missing golang stage fails',()=>assert.deepEqual(run({dockerfile:docker('')}),['docker/Dockerfile must have exactly one FROM golang:<X.Y.Z>-... stage; found 0']));
test('two golang stages fail',()=>assert.deepEqual(run({dockerfile:`${docker()}\nFROM golang:1.27.4-alpine AS extra`}),['docker/Dockerfile must have exactly one FROM golang:<X.Y.Z>-... stage; found 2']));
test('missing files are reported',()=>assert.deepEqual(check({}),['go.mod is missing','web/.nvmrc is missing','docker/Dockerfile is missing']));
