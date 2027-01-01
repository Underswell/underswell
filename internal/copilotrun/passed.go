package copilotrun

import "strings"

// passedOver change nothing for the judge. A type that is neither here nor judged stops the turn.
var passedOver = strings.Fields(`session.custom_agents_updated session.skills_loaded session.info
 session.auto_mode_resolved session.managed_settings_resolved session.tools_updated session.usage_checkpoint
 session.background_tasks_changed session.warning commands.changed instruction.update user.message
 assistant.turn_start assistant.turn_end assistant.reasoning assistant.idle model.call_finished
 model.call_final_result abort agent.interrupted prompt_cache_break session.compaction_start
 session.compaction_complete session.compaction_summarized session.truncation session.usage_info
 session.usage_record session.quota_observation session.title_changed session.context_changed session.idle
 session.shutdown session.tool_baseline session.tool_outcomes_recorded session.auto_tier_recommendation
 assistant.usage assistant.turn_retry assistant.intent assistant.service_tier_wait model.call_failure
 tool.execution_progress`)
