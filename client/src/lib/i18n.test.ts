import { expect, test } from 'bun:test';
import { copy, eventLabels } from './i18n';

test('all incident types have human labels', () => {
  for (const type of ['deviation', 'gps_loss', 'outlier', 'delay', 'accident', 'congestion']) {
    expect(eventLabels[type]?.length).toBeGreaterThan(2);
  }
});

test('quality tips explain the metrics instead of leaving bare acronyms', () => {
  expect(copy.quality.precisionTip).toContain('Precision');
  expect(copy.quality.recallTip).toContain('Recall');
  expect(copy.quality.f1Tip).toContain('F1');
  expect(copy.quality.precisionTip.length).toBeGreaterThan(40);
});

test('demo and stale states have explicit user-facing text', () => {
  expect(copy.live.demoData).toContain('DEMO DATA');
  expect(copy.live.stale).toBe('Данные устарели');
  expect(copy.live.noScenario.length).toBeGreaterThan(10);
});
