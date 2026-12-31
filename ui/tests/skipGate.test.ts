import { afterEach, describe, expect, it, vi } from 'vitest';

import {
  evaluateSkips,
  REQUIRED_IN_CI_TAG,
  SKIP_ALLOWLIST,
  testsThatDidNotRun,
} from './e2e/skipGate';

const skipMock = vi.fn((condition: boolean, reason?: string) => {
  throw new Error(`skip:${condition}:${reason}`);
});

vi.mock('./e2e/fixtures/project', () => ({
  test: { skip: skipMock },
}));

/**
 * The skip-budget gate is what stops CI going green because a core flow
 * skipped itself (#26628). These tests pin the three behaviours the gate
 * promises: a required-in-CI skip is a violation, an unallowlisted skip is
 * a violation, and an allowlisted skip is not - plus the precondition
 * helper failing in CI while self-skipping locally.
 */
describe('evaluateSkips', () => {
  it('fails a required-in-CI test that skipped', () => {
    const violations = evaluateSkips([
      {
        title: 'Register and connect a Kubernetes cluster via kubeconfig upload',
        tags: ['@connections', REQUIRED_IN_CI_TAG],
        expectedStatus: 'skipped',
      },
    ]);

    expect(violations).toHaveLength(1);
    expect(violations[0]).toContain('Required-in-CI test skipped');
  });

  it('fails a skipped test with no allowlist entry', () => {
    const violations = evaluateSkips([
      { title: 'Some brand new self-skip', tags: [], expectedStatus: 'skipped' },
    ]);

    expect(violations).toHaveLength(1);
    expect(violations[0]).toContain('Unallowlisted skipped test');
    expect(violations[0]).toContain('SKIP_ALLOWLIST');
  });

  it('passes when every skip is allowlisted', () => {
    const skipped = SKIP_ALLOWLIST.map((entry) => ({
      title: entry.title,
      tags: [],
      expectedStatus: 'skipped',
    }));

    expect(evaluateSkips(skipped)).toEqual([]);
  });

  it('passes a run with no skips', () => {
    expect(evaluateSkips([])).toEqual([]);
  });

  // When a test in a describe.serial fails, Playwright reports every later
  // test in that group as skipped without running it, and leaves its
  // expectedStatus at 'passed'. Those are not self-skips: the failure that
  // stopped them already fails the run.
  it('does not count tests that did not run after an earlier serial failure', () => {
    const skipped = [
      {
        title: 'Transition a Kubernetes connection to a different state',
        tags: ['@connections', REQUIRED_IN_CI_TAG],
        expectedStatus: 'passed',
      },
      { title: 'A later case in the same serial group', tags: [], expectedStatus: 'passed' },
    ];

    expect(evaluateSkips(skipped)).toEqual([]);
    expect(testsThatDidNotRun(skipped)).toEqual([
      'Transition a Kubernetes connection to a different state',
      'A later case in the same serial group',
    ]);
  });

  it('still counts declared skips in a run that also has tests that did not run', () => {
    const skipped = [
      { title: 'A later case in the same serial group', tags: [], expectedStatus: 'passed' },
      { title: 'Some brand new self-skip', tags: [], expectedStatus: 'skipped' },
      {
        title: 'Register and connect a Kubernetes cluster via kubeconfig upload',
        tags: [REQUIRED_IN_CI_TAG],
        expectedStatus: 'skipped',
      },
    ];

    const violations = evaluateSkips(skipped);

    expect(violations).toHaveLength(2);
    expect(violations[0]).toContain('Unallowlisted skipped test: "Some brand new self-skip"');
    expect(violations[1]).toContain('Required-in-CI test skipped');
    expect(testsThatDidNotRun(skipped)).toEqual(['A later case in the same serial group']);
  });

  it('keeps a reason on every allowlist entry', () => {
    for (const entry of SKIP_ALLOWLIST) {
      expect(entry.reason.length, entry.title).toBeGreaterThan(10);
    }
  });
});

describe('requirePrecondition', () => {
  afterEach(() => {
    vi.unstubAllEnvs();
    skipMock.mockClear();
  });

  it('fails instead of skipping when CI is set', async () => {
    vi.stubEnv('CI', 'true');
    const { requirePrecondition } = await import('./e2e/utils/requiredInCi');

    expect(() => requirePrecondition('Context discovery failed.')).toThrow(
      'Required-in-CI precondition failed: Context discovery failed.',
    );
    expect(skipMock).not.toHaveBeenCalled();
  });

  it('self-skips locally when CI is not set', async () => {
    vi.stubEnv('CI', undefined);
    const { requirePrecondition } = await import('./e2e/utils/requiredInCi');

    expect(() => requirePrecondition('No host kubeconfig available.')).toThrow(
      'skip:true:No host kubeconfig available.',
    );
    expect(skipMock).toHaveBeenCalledWith(true, 'No host kubeconfig available.');
  });
});
