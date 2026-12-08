import { isValid } from './validation';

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
