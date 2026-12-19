import { isValid } from './validation';
import type { GitHubQuery } from './types/query';

describe('Team Members query validation', () => {
  it.each([
    { refId: 'A', queryType: 'Team_Members' },
    { refId: 'A', queryType: 'Team_Members', owner: 'grafana' },
    { refId: 'A', queryType: 'Team_Members', owner: 'grafana', options: { teamSlug: '  ' } },
    { refId: 'A', queryType: 'Team_Members', owner: '  ', options: { teamSlug: 'data-sources' } },
  ])('rejects incomplete or whitespace-only values: %o', (query) => {
    expect(isValid(query as never)).toBe(false);
  });

  it('accepts a valid organization and slug without a repository', () => {
    expect(
      isValid({ refId: 'A', queryType: 'Team_Members', owner: 'grafana', options: { teamSlug: 'data-sources' } })
    ).toBe(true);
  });
});

const query: GitHubQuery = {
  refId: 'A',
  queryType: 'Merge_Queue_Timings',
  owner: 'github',
  repository: 'docs',
};

describe('Merge Queue Timings query validation', () => {
  it('accepts an owner and repository without extra options', () => {
    expect(isValid(query)).toBe(true);
  });

  it.each(['owner', 'repository'] as const)('requires %s', (key) => {
    expect(isValid({ ...query, [key]: undefined })).toBe(false);
  });
});
