import type { components } from "./schema";

export type User = components["schemas"]["User"];
export type Workspace = components["schemas"]["Workspace"];
export type WorkspaceRole = components["schemas"]["WorkspaceRole"];
export type WorkspaceMember = components["schemas"]["WorkspaceMember"];
export type WorkspaceSecret = components["schemas"]["WorkspaceSecret"];
export type SecretProvider = components["schemas"]["SecretProvider"];
export type APIKey = components["schemas"]["APIKey"];
export type APIKeyCreated = components["schemas"]["APIKeyCreated"];
export type Project = components["schemas"]["Project"];
export type RunnerType = components["schemas"]["RunnerType"];
export type RunnerModelOption = components["schemas"]["RunnerModelOption"];
export type ExecutionMode = components["schemas"]["ExecutionMode"];
export type RunExecutionMode = components["schemas"]["RunExecutionMode"];
export type LocalBranchMode = components["schemas"]["LocalBranchMode"];
export type LocalRepoGitStatus = components["schemas"]["LocalRepoGitStatus"];
export type Issue = components["schemas"]["Issue"];
export type IssueStatus = components["schemas"]["IssueStatus"];
export type IssuePriority = components["schemas"]["IssuePriority"];
export type AcceptanceCriterion = components["schemas"]["AcceptanceCriterion"];
export type IssueComment = components["schemas"]["IssueComment"];
export type IssueDetail = components["schemas"]["IssueDetail"];
export type AgentRun = components["schemas"]["AgentRun"];
export type AgentRunStatus = components["schemas"]["AgentRunStatus"];
export type AgentRunEvent = components["schemas"]["AgentRunEvent"];
export type AgentRunDetail = components["schemas"]["AgentRunDetail"];
export type AgentRunDiff = components["schemas"]["AgentRunDiff"];
export type GitHubRepository = components["schemas"]["GitHubRepository"];
export type GitHubVerifyResult = components["schemas"]["GitHubVerifyResult"];
export type AuthTokensPayload = components["schemas"]["AuthTokensPayload"];

export type APIEnvelope<T> = {
  success: boolean;
  message: string;
  data: T;
  error?: unknown;
};
