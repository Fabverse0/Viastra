import { m } from '#lib/paraglide/messages.js';

const texts: Record<string, () => string> = {
	missing_frontmatter: m.issue_missing_frontmatter,
	invalid_frontmatter: m.issue_invalid_frontmatter,
	invalid_format: m.issue_invalid_format,
	invalid_period: m.issue_invalid_period,
	unclosed_code_block: m.issue_unclosed_code_block,
	unclosed_comment: m.issue_unclosed_comment,
	too_many_entries: m.issue_too_many_entries,
	unknown_heading: m.issue_unknown_heading,
	invalid_area_name: m.issue_invalid_area_name,
	area_archived: m.issue_area_archived,
	goal_outside_area: m.issue_goal_outside_area,
	invalid_goal_title: m.error_title,
	duplicate_goal: m.issue_duplicate_goal,
	invalid_description: m.error_description,
	milestone_outside_goal: m.issue_milestone_outside_goal,
	invalid_milestone_title: m.error_title,
	unknown_attribute: m.issue_unknown_attribute,
	duplicate_attribute: m.issue_duplicate_attribute,
	invalid_progress: m.issue_invalid_progress,
	missing_target: m.issue_missing_target,
	invalid_target: m.issue_invalid_target,
	invalid_unit: m.error_unit,
	target_not_allowed: m.issue_target_not_allowed,
	invalid_due_date: m.issue_invalid_due_date,
	invalid_celebrate: m.issue_invalid_celebrate,
	area_text_ignored: m.issue_area_text_ignored,
	milestone_text_ignored: m.issue_milestone_text_ignored,
	code_block_skipped: m.issue_code_block_skipped,
	attribute_in_description: m.issue_attribute_in_description
};

export function issueText(code: string): string {
	return texts[code]?.() ?? m.import_unknown_issue({ code });
}
