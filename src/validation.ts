import { isEmpty } from 'lodash';
import { ProjectQueryType } from './constants';
import type { GitHubQuery } from './types/query';

export const isValid = (query: GitHubQuery): boolean => {
  if (query.queryType === 'Security_Advisories') {
    return !!query.owner?.trim();
  }
  if (query.queryType === 'Repositories' || query.queryType === 'Code_Scanning') {
    if (isEmpty(query.owner)) {
      return false;
    }
  }
  if (
    query.queryType === 'Team_Members' &&
    (isEmpty(query.owner?.trim()) || isEmpty(query.options?.teamSlug?.trim()))
  ) {
    return false;
  }
  if (
    query.queryType === 'Commits' ||
    query.queryType === 'Commit_Files' ||
    query.queryType === 'Check_Runs' ||
    query.queryType === 'Workflow_Runs' ||
    query.queryType === 'Workflow_Job_Steps' ||
    query.queryType === 'Contributors' ||
    query.queryType === 'Tags' ||
    query.queryType === 'Releases' ||
    query.queryType === 'Merge_Queue_Timings' ||
    query.queryType === 'Labels' ||
    query.queryType === 'Milestones' ||
    query.queryType === 'Vulnerabilities' ||
    query.queryType === 'Pull_Request_Files' ||
    query.queryType === 'Pull_Requests_For_Branches' ||
    query.queryType === 'Stargazers'
  ) {
    if (isEmpty(query.owner) || isEmpty(query.repository)) {
      return false;
    }
  }
  if (query.queryType === 'Pull_Requests_For_Branches' && isEmpty(query.options?.branches)) {
    return false;
  }
  if (query.queryType === 'Webhook_Deliveries') {
    if (isEmpty(query.owner) || isEmpty(query.options?.hookId)) {
      return false;
    }
  }
  if (query.queryType === 'Projects') {
    if (isEmpty(query.options?.user) && query.options?.kind === ProjectQueryType.USER) {
      return false;
    }
    if (isEmpty(query.options?.organization)) {
      return false;
    }
  }
  return !!query.queryType;
};
