import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'

const source = readFileSync(new URL('./AgentEditorModal.vue', import.meta.url), 'utf8')

test('editing an agent closes the editor after a successful save', () => {
  const editBranch = source.match(
    /if \(editorMode\.value === 'create'\) \{[\s\S]*?\} else \{([\s\S]*?)handleClose\(\);\r?\n    \}/
  )?.[1]

  assert.ok(editBranch, 'expected to find the edit/save branch')
  assert.match(editBranch, /await updateAgent\(agentId, formData\.value\)/)
  assert.match(editBranch, /MessagePlugin\.success\(t\('agent\.messages\.updated'\)\)/)
  assert.match(editBranch, /emit\('success', updated\)/)
})

test('the first successful create stays open for integration setup', () => {
  const createBranch = source.match(
    /if \(editorMode\.value === 'create'\) \{([\s\S]*?)^\s{4}\} else \{/m
  )?.[1]

  assert.ok(createBranch, 'expected to find the create branch')
  assert.doesNotMatch(createBranch, /handleClose\(\)/)
  assert.match(createBranch, /savedAgent\.value = created;/)
})

test('save button labels distinguish create from save-and-close', () => {
  assert.match(
    source,
    /const saveButtonLabel = computed\(\(\) =>\s*editorMode\.value === 'create'\s*\? t\('agent\.editor\.buttons\.create'\)\s*: t\('agent\.editor\.buttons\.saveAndClose'\)\s*\)/
  )
  assert.match(source, /saveButtonLabel/)
})

test('shows a post-create hint after the first successful save', () => {
  assert.match(source, /const isPostCreateSession = computed\(\(\) => !!savedAgent\.value\)/)
  assert.match(source, /settings-footer-note/)
  assert.match(source, /agent\.editor\.postCreateHint\.title/)
})

test('warns when selected knowledge bases are no longer visible', () => {
  assert.match(source, /const staleSelectedKbCount = computed/)
  assert.match(source, /agent\.editor\.staleKnowledgeBasesWarn/)
  assert.doesNotMatch(source, /knowledge_bases\s*=\s*knowledge_bases\.filter/)
})
