import { StatusTone } from '$lib/components/status';
import type { AgentResponse } from '$lib/sdk';

export interface AgentStatus {
	label: string;
	tone: StatusTone;
}

const OFFLINE: AgentStatus = { label: 'Offline', tone: StatusTone.ACTION };
const PAUSED: AgentStatus = { label: 'Paused', tone: StatusTone.WAITING };
const ONLINE: AgentStatus = { label: 'Online', tone: StatusTone.DONE };

/** Offline first: a paused agent that is offline takes no jobs either way. */
export function agentStatus(agent: Pick<AgentResponse, 'online' | 'draining'>): AgentStatus {
	if (!agent.online) return OFFLINE;
	return agent.draining ? PAUSED : ONLINE;
}
