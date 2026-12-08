import { test, expect } from '@grafana/plugin-e2e';
import type { Page } from '@playwright/test';
import { components } from '../src/components/selectors';
import { githubBranchesResponse, githubResponse } from './mocks/github-response';

const type = 'grafana-github-datasource';
let datasourceName = '';

test.beforeAll(async ({ createDataSource }) => {
  const datasource = await createDataSource({ type });
  datasourceName = datasource.name;
});

function panelTableCell(page: Page, name: string) {
  // The visualization picker can render a second copy of the table.
  const panelContent = page.getByTestId('data-testid panel content');
  return panelContent
    .getByRole('gridcell', { name, exact: true })
    .or(panelContent.getByRole('cell', { name, exact: true }));
}

test('QueryEditor smoke test', async ({ panelEditPage, page }) => {
  await panelEditPage.mockQueryDataResponse(githubResponse);
  await panelEditPage.toggleTableView();
  await panelEditPage.datasource.set(datasourceName);
  const queryTypeContainer = panelEditPage.getByGrafanaSelector(components.QueryEditor.QueryType.container.ariaLabel);
  await queryTypeContainer.getByRole('combobox').click();
  await page.getByRole('listbox').getByRole('option', { name: 'Releases' }).click();
  await panelEditPage.getByGrafanaSelector(components.QueryEditor.Owner.input).fill('grafana');
  await panelEditPage.getByGrafanaSelector(components.QueryEditor.Repository.input).fill('grafana-github-datasource');

  await panelEditPage.refreshPanel();
  await expect(panelTableCell(page, 'grafana-github-datasource v1.5.7')).toBeVisible();
});

test('Team Members query renders GitHub errors without crashing the editor', async ({ panelEditPage, page }) => {
  const pageErrors: Error[] = [];
  page.on('pageerror', (error) => pageErrors.push(error));
  await panelEditPage.mockQueryDataResponse({
    results: {
      A: {
        status: 500,
        error: 'could not refresh installation token: GitHub API request timed out',
        frames: [
          {
            schema: {
              name: 'team_members',
              refId: 'A',
              fields: [
                { name: 'login', type: 'string', typeInfo: { frame: 'string' } },
                { name: 'name', type: 'string', typeInfo: { frame: 'string' } },
                { name: 'url', type: 'string', typeInfo: { frame: 'string' } },
              ],
            },
            data: { values: [[], [], []] },
          },
        ],
      },
    },
  });
  await panelEditPage.toggleTableView();
  await panelEditPage.datasource.set(datasourceName);

  const queryTypeContainer = panelEditPage.getByGrafanaSelector(components.QueryEditor.QueryType.container.ariaLabel);
  // Filter the virtualized dropdown so the Team Members option is rendered.
  await queryTypeContainer.getByRole('combobox').fill('Team Members');
  await page.getByRole('listbox').getByRole('option', { name: 'Team Members', exact: true }).click();
  await panelEditPage.getByGrafanaSelector(components.QueryEditor.Owner.input).fill('grafana');
  await page.getByRole('textbox', { name: 'GitHub team slug' }).fill('data-sources');
  await page.getByRole('textbox', { name: 'GitHub team slug' }).blur();

  await expect(panelEditPage.refreshPanel()).toBeOK();
  await expect(page.getByText('could not refresh installation token: GitHub API request timed out')).toBeVisible();
  await expect(page.getByRole('textbox', { name: 'GitHub team slug' })).toBeVisible();
  expect(pageErrors).toHaveLength(0);
});

test('Branches query sends its filter and renders the response', async ({ panelEditPage, page }) => {
  await panelEditPage.mockQueryDataResponse(githubBranchesResponse);
  await panelEditPage.datasource.set(datasourceName);

  const queryTypeContainer = panelEditPage.getByGrafanaSelector(components.QueryEditor.QueryType.container.ariaLabel);
  await queryTypeContainer.getByRole('combobox').click();
  await page.getByRole('listbox').getByRole('option', { name: 'Branches', exact: true }).click();
  await panelEditPage.getByGrafanaSelector(components.QueryEditor.Owner.input).fill('grafana');
  await panelEditPage.getByGrafanaSelector(components.QueryEditor.Repository.input).fill('github-datasource');
  await page.getByRole('textbox', { name: 'Branch filter' }).fill('release/');
  await page.getByRole('textbox', { name: 'Branch filter' }).blur();

  const queryDataRequest = panelEditPage.waitForQueryDataRequest();
  await expect(panelEditPage.refreshPanel()).toBeOK();
  const request = await queryDataRequest;
  expect(request.postDataJSON().queries[0]).toMatchObject({
    queryType: 'Branches',
    owner: 'grafana',
    repository: 'github-datasource',
    options: { query: 'release/' },
  });
  // Grafana can pick a visualization when the first query returns and turn off table view.
  await panelEditPage.toggleTableView();
  await expect(panelTableCell(page, 'release/2.9')).toBeVisible();
});
