export const TOOLS = [
  { id: 'devin', name: 'Devin', unit: 'ACUs' },
  { id: 'copilot', name: 'GitHub Copilot', unit: 'requisições' },
  { id: 'bedrock', name: 'Amazon Bedrock', unit: 'tokens' },
] as const;

export type Tool = (typeof TOOLS)[number]['id'];

export interface ToolUsage {
  quantity: number;
  cost_usd: number;
  events: number;
}

export interface Summary {
  developer_id: string;
  /** AAAA-MM, em UTC. */
  month: string;
  total_cost_usd: number;
  total_events: number;
  by_tool: Record<Tool, ToolUsage>;
  /** Nulo quando não houve consumo no mês. */
  last_activity: string | null;
}

export interface UsageEvent {
  event_id: string;
  tool: Tool;
  quantity: number;
  cost_usd: number;
  timestamp: string;
}

export interface UsageQuery {
  developerId: string;
  month: string;
}

export interface EventPage {
  items: UsageEvent[];
  next_token?: string;
}

export interface Usage {
  summary: Summary;
  history: EventPage;
}
