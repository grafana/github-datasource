import { QueryType } from './types/query';

export const QueryTypes = [
  'Check_Runs',
  'Code_Scanning',
  'Commits',
  'Commit_Files',
  'Issues',
  'Contributors',
  'Tags',
  'Branches',
  'Releases',
  'Merge_Queue_Timings',
  'Pull_Requests',
  'Pull_Requests_For_Branches',
  'Pull_Request_Reviews',
  'Pull_Request_Files',
  'Labels',
  'Repositories',
  'Organizations',
  'Team_Members',
  'GraphQL',
  'Milestones',
  'Packages',
  'Vulnerabilities',
  'Projects',
  'ProjectItems',
  'Stargazers',
  'Workflows',
  'Workflow_Usage',
  'Workflow_Runs',
  'Workflow_Job_Steps',
  'Deployments',
  'Webhook_Deliveries',
  'Security_Advisories',
] as const;

export const DefaultQueryType: QueryType = 'Issues';

export enum PackageType {
  NPM = 'NPM',
  RUBYGEMS = 'RUBYGEMS',
  MAVEN = 'MAVEN',
  DOCKER = 'DOCKER',
  DEBIAN = 'DEBIAN',
  NUGET = 'NUGET',
  PYPI = 'PYPI',
}

export enum PullRequestTimeField {
  ClosedAt,
  CreatedAt,
  MergedAt,
  UpdatedAt,
  None,
}

export enum IssueTimeField {
  CreatedAt,
  ClosedAt,
  UpdatedAt,
}

export enum WorkflowsTimeField {
  None,
  CreatedAt,
  UpdatedAt,
}

export enum ProjectQueryType {
  ORG = 0,
  USER = 1,
}

export enum WebhookDeliveryStatus {
  All = 'all',
  Success = 'success',
  Failure = 'failure',
}
