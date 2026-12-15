// The build plan's steps, named as the GitHub milestones are. Pages use these
// ids in <Status milestone="..." /> so the roadmap and every page stay in step.
export const milestones = {
	foundation: 'Step 1: Foundation',
	backend: 'Step 2: Backend',
	frontend: 'Step 3: Frontend',
	ai: 'Step 4: AI',
	android: 'Step 5: Android',
	cutover: 'Step 6: Cutover',
} as const

export type MilestoneId = keyof typeof milestones
