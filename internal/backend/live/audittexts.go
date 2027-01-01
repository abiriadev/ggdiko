package live

// What Discord's audit log says, as its own client has it. {user} did it,
// {target} is what it was done to and {channel} where; {1|a role|# roles}
// is the first for one and the second, with the number, for more. What
// stands in <> stands out, as a target and a channel always do.
var auditTitles = map[int]string{
	1:  "{user} made changes to {target}",
	11: "{user} made changes to {target}", 12: "{user} removed {target}",
	13: "{user} created channel overrides for {target}", 14: "{user} updated channel overrides for {target}", 15: "{user} removed channel overrides for {target}",
	16: "{user} moved <{1|a channel|# channels}>",
	20: "{user} kicked {target}", 21: "{user} pruned <{1|a member|# members}>", 22: "{user} banned {target}", 23: "{user} removed the ban for {target}",
	24: "{user} updated {target}", 25: "{user} updated roles for {target}",
	28: "{user} added {target} to the server",
	30: "{user} created the role {target}", 31: "{user} updated the role {target}", 32: "{user} deleted the role {target}",
	33: "{user} moved <{1|a role|# roles}>",
	40: "{user} created an invite {target}", 41: "{user} updated an invite {target}", 42: "{user} deleted an invite {target}",
	50: "{user} created the webhook {target}", 51: "{user} updated the webhook {target}", 52: "{user} deleted the webhook {target}",
	60: "{user} created the emoji {target}", 61: "{user} updated the emoji {target}", 62: "{user} deleted the emoji {target}",
	72: "{user} deleted <{1|a message|# messages}> by {target} in {channel}", 73: "{user} deleted <{1|a message|# messages}> in {target}",
	74: "{user} pinned a message by {target} in {channel}", 75: "{user} unpinned a message by {target} in {channel}",
	80: "{user} added an integration for {target}", 81: "{user} updated the integration for {target}", 82: "{user} deleted the integration for {target}",
	83: "{user} started the stage for {channel}", 84: "{user} updated the stage for {channel}", 85: "{user} ended the stage for {channel}",
	90: "{user} created the sticker {target}", 91: "{user} updated the sticker {target}", 92: "{user} deleted the sticker {target}",
	100: "{user} scheduled the event {target}", 101: "{user} updated the scheduled event {target}", 102: "{user} canceled the scheduled event {target}",
	111: "{user} made changes to the thread {target}", 112: "{user} deleted the thread {target}",
	121: "{user} updated permissions for {target}",
	130: "{user} uploaded a Soundboard sound", 131: "{user} updated a Soundboard sound", 132: "{user} deleted a Soundboard sound",
	140: "{user} created AutoMod rule {target}", 141: "{user} updated AutoMod rule {target}", 142: "{user} deleted AutoMod rule {target}",
	143: "AutoMod blocked a message sent by {target} in {channel}", 144: "AutoMod flagged a message sent by {target} in {channel}",
	145: "AutoMod timed out {target} for a message posted in {channel}", 146: "AutoMod quarantined {user} for violating content in their user profile",
	150: "{user} applied for monetization", 151: "{user} accepted terms for monetization",
	163: "{user} created a new customization question", 164: "{user} updated the customization question {target}", 165: "{user} deleted the customization question {target}",
	166: "{user} started onboarding for this server", 167: "{user} updated onboarding for this server",
	171: "{user} featured something on Home", 172: "{user} removed an item from Home",
	190: "{user} created the Server Guide for this server", 191: "{user} updated the Server Guide for this server",
	192: "{user} set a Voice Channel Status in {channel}", 193: "{user} removed a Voice Channel Status in {channel}",
	200: "{user} updated an event recurrence for {target} at {day}", 201: "{user} updated an event recurrence for {target} at {day}", 202: "{user} reset an event recurrence for {target} at {day}",
	210: "{user} updated member application settings", 211: "{user} updated server profile settings",
	212: "{user} updated Pin Messages permission", 213: "{user} updated Bypass Slowmode permission",
}

// auditChannels say what kind of channel was made, and auditThreads of a
// thread, by Discord's numbers.
var (
	auditChannels = map[float64]string{2: "a voice channel", 4: "a category", 5: "an announcement channel", 13: "a stage channel", 15: "a forum channel", 16: "a media channel"}
	auditThreads  = map[float64]string{10: "an announcement thread", 12: "a private thread"}
)

// auditLine says a change. set is for a new value, changed for one in
// place of another, and gone for one that was taken away; by is for
// certain values, set then for any other; one with "to " before it is for
// a value that was another.
type auditLine struct {
	set, changed, gone string
	by                 map[string]string
}

// either is a line of something that is on or off.
func either(on, off string) auditLine { return auditLine{set: off, by: map[string]string{"true": on}} }

func named(set string) auditLine {
	return auditLine{set: set, changed: "Changed the name from <{old}> to <{new}>"}
}

func described(set string) auditLine {
	return auditLine{set: set, changed: "Changed the description from <{old}> to <{new}>"}
}

var (
	auditSlow = auditLine{set: "Set slowmode to <{n|# second|# seconds}>", by: map[string]string{"0": "Set slowmode disabled", "to 0": "Disabled slowmode"}}
	auditTags = map[string]auditLine{
		"tag_add": {set: "Added tag <{new}>"}, "tag_edit": {set: "Updated tag from <{old}> to <{new}>"}, "tag_delete": {set: "Deleted tag <{new}>"},
	}
	auditGranted = map[string]auditLine{
		"reset": {set: "<Reset> {n|a permission|permissions} for <{for}>"},
		"allow": {set: "<Granted> {n|a permission|permissions} for <{for}>"},
		"deny":  {set: "<Denied> {n|a permission|permissions} for <{for}>"},
	}
	auditClosed = auditLine{by: map[string]string{"2": "Set the privacy level to <Closed>", "1": "Set the privacy level to <Public>"}}
)

// auditLines are what may have changed of each kind of target, by the
// names Discord's API has. What is not here is not told.
var auditLines = map[auditKind]map[string]auditLine{
	onServer: {
		"name":                      {set: "Set the server name to <{new}>"},
		"description":               {set: "Set the server description to <{new}>", gone: "<Cleared> the server description"},
		"icon_hash":                 {set: "Set the server icon"},
		"splash_hash":               {set: "Set the server invite background"},
		"discovery_splash_hash":     {set: "Set the Server Discovery background"},
		"banner_hash":               {set: "Set the server banner", gone: "Removed the server banner"},
		"owner_id":                  {set: "Passed ownership to <{new}>"},
		"region":                    {set: "Set the voice region to <{new}>"},
		"preferred_locale":          {set: "Set the preferred locale to <{new}>"},
		"afk_channel_id":            {set: "Set the inactive channel to <{new}>", gone: "<Cleared> the inactive channel"},
		"afk_timeout":               {set: "Set the inactive timeout to <{new}> minutes"},
		"system_channel_id":         {set: "Set the welcome notification channel to <{new}>", gone: "<Disabled> the welcome notification messages"},
		"rules_channel_id":          {set: "Set the rules channel to <{new}>", gone: "<Cleared> the rules channel"},
		"public_updates_channel_id": {set: "Set the Community Server updates channel to <{new}>", gone: "<Cleared> the Community Server updates channel"},
		"mfa_level":                 {by: map[string]string{"0": "<Disabled> two-factor authentication requirement", "1": "<Enabled> two-factor authentication requirement"}},
		"widget_enabled":            either("<Enabled> the widget", "<Disabled> the widget"),
		"widget_channel_id":         {set: "Set the widget channel to <{new}>", gone: "<Removed> the widget channel"},
		"verification_level": {by: map[string]string{
			"0": "Set the server verification level to <None>", "1": "Set the server verification level to <Low>", "2": "Set the server verification level to <Medium>",
			"3": "Set the server verification level to <High>", "4": "Set the server verification level to <Very High>"}},
		"default_message_notifications": {by: map[string]string{
			"0": "Set the default message notification setting to <All Messages>", "1": "Set the default message notification setting to <Only Mentions>"}},
		"vanity_url_code": {set: "Set the Custom Invite Link to <{new}>", gone: "<Removed> the Custom Invite Link"},
		"explicit_content_filter": {by: map[string]string{
			"0": "<Disabled> the explicit content filter", "1": "Set the explicit content filter to scan messages from <members without a role>",
			"2": "Set the explicit content filter to scan messages from <all members>"}},
		"premium_progress_bar_enabled": either("Turned <on> the Boost progress bar", "Turned <off> the Boost progress bar"),
		"join_notifications":           {set: "Set system channel welcome messages to <{new}>"},
		"premium_subscriptions":        {set: "Set system channel boost notifications to <{new}>"},
		"reminder_notifications":       {set: "Set system channel server setup tips to <{new}>"},
		"join_notification_replies":    {set: "Set system channel welcome stickers to <{new}>"},
	},
	onChannel: {
		"name":                named("Set the name to <{new}>"),
		"position":            {set: "In position <{new}>", changed: "Moved from <{old}> to <{new}>"},
		"parent_id":           {set: "Added to category <{new}>", changed: "Moved from category <{old}> to <{new}>", gone: "Removed from category <{old}>"},
		"topic":               {set: "Set the topic to <{new}>", changed: "Changed the topic to <{new}>", gone: "<Cleared> the topic"},
		"bitrate":             {set: "Set the bitrate to <{new}>", changed: "Changed the bitrate to <{new}>"},
		"rtc_region":          {set: "Set the region override to <{new}>", changed: "Changed the region override from <{old}> to <{new}>", gone: "Removed the region override"},
		"user_limit":          {set: "Set the user limit to <{new}>", changed: "Changed the user limit to <{new}>"},
		"rate_limit_per_user": auditSlow,
		"nsfw":                either("Marked the channel as age-restricted", "Unmarked the channel as age-restricted"),
		"type":                {set: "Set the type to <{new}>", changed: "Changed the type from <{old}> to <{new}>"},
		"video_quality_mode":  {set: "Set the video quality mode to <{new}>"},
		"default_auto_archive_duration": {set: "Set default hide duration to <{n|# minute|# minutes}>", changed: "Changed default hide duration to <{n|# minute|# minutes}>",
			by: map[string]string{"0": "Removed default hide duration"}},
		"default_thread_rate_limit_per_user": {set: "Set default thread slowmode to <{n|# second|# seconds}>", changed: "Changed default thread slowmode to <{n|# second|# seconds}>",
			gone: "Disabled default thread slowmode"},
		"flags":      {set: "Changed channel settings"},
		"allow":      auditGranted["allow"],
		"deny":       auditGranted["deny"],
		"reset":      auditGranted["reset"],
		"tag_add":    auditTags["tag_add"],
		"tag_edit":   auditTags["tag_edit"],
		"tag_delete": auditTags["tag_delete"],
	},
	onMember: {
		"nick":                         {set: "Set their nickname to <{new}>", changed: "Changed their nickname from <{old}> to <{new}>", gone: "<Removed> their nickname of <{old}>"},
		"deaf":                         either("<Deafened> them", "<Undeafened> them"),
		"mute":                         either("<Muted> them", "<Unmuted> them"),
		"$remove":                      {set: "<Removed> {n|a role|some roles}"},
		"$add":                         {set: "<Added> {n|a role|some roles}"},
		"prune_delete_days":            {set: "For <{n|a day|# days}> of inactivity"},
		"communication_disabled_until": {set: "Set timeout for user until <{new}>", gone: "Removed timeout"},
		"bypasses_verification":        either("manually verified them", "removed their manual verification"),
	},
	onRole: {
		"name":          named("With the name <{new}>"),
		"description":   described("With the description <{new}>"),
		"allow":         {set: "<Granted> {n|permission|permissions}"},
		"deny":          {set: "<Denied> {n|permission|permissions}"},
		"color":         {set: "Set the color to <{new}> {dot}", by: map[string]string{"#000000": "With no color"}},
		"hoist":         either("Hoisted", "Not hoisted"),
		"mentionable":   either("Mentionable", "Not mentionable"),
		"icon_hash":     {set: "Set the icon"},
		"unicode_emoji": {set: "Set the unicode emoji"},
	},
	onQuestion: {
		"title":         {set: "Set the title to empty", changed: "Changed the title from <{old}> to <{new}>"},
		"description":   described("Set the description to <{new}>"),
		"options":       {set: "Changed answers for customization question"},
		"single_select": either("Set the customization question to single select", "Set the customization question to multi select"),
		"required":      either("Set the customization question to required", "Set the customization question to optional"),
	},
	onOnboarding: {
		"default_channel_ids":       {set: "Set {n|# default channel|# default channels}"},
		"enable_default_channels":   either("Set default channels to enabled", "Set default channels to disabled"),
		"enable_onboarding_prompts": either("Set customization questions to enabled", "Set customization questions to disabled"),
		"enabled":                   either("Enabled Onboarding", "Disabled Onboarding"),
		"mode":                      {by: map[string]string{"0": "Set onboarding to Regular Mode", "1": "Set onboarding to Advanced Mode"}},
	},
	onGuide: {
		"welcome_message":    {set: "Changed the welcome message"},
		"new_member_actions": {set: "Changed the new member To Dos"},
		"resource_channels":  {set: "Changed resource channels"},
	},
	onInvite: {
		"code":       {set: "With code <{new}>"},
		"channel_id": {set: "For channel <{new}>"},
		"max_uses":   {set: "Which expires after <{new}> uses", by: map[string]string{"0": "Which has <unlimited> uses"}},
		"max_age":    {set: "Which expires after <{new}>", by: map[string]string{"Never": "Which <never> expires"}},
		"temporary":  either("With temporary <on>", "With temporary <off>"),
		"flags":      {by: map[string]string{"1": "Which is a <guest> invite"}},
		"role_ids":   {set: "With <{n|a role|some roles}>"},
	},
	onWebhook: {
		"channel_id":  {set: "With channel <{new}>", changed: "Changed the channel to <{new}>"},
		"name":        named("With name <{new}>"),
		"avatar_hash": {set: "Changed the avatar"},
	},
	onEmoji: {"name": named("With the name <{new}>")},
	onSticker: {
		"name":        named("With the name <{new}>"),
		"tags":        {set: "With the tags <{new}>", changed: "Changed the tags from <{old}> to <{new}>"},
		"description": described("With the description <{new}>"),
	},
	onIntegration: {
		"enable_emoticons":    either("Enabled emoticons", "Disabled custom emoticons"),
		"expire_behavior":     {by: map[string]string{"0": "Set the expired sub behavior to <Remove Role>", "1": "Set the expired sub behavior to <Kick>"}},
		"expire_grace_period": {set: "Set the expire grace period to <{n|a day|# days}>"},
	},
	onStage: {
		"topic":         {set: "Set the topic to <{new}>", changed: "Changed the topic to <{new}>"},
		"privacy_level": auditClosed,
	},
	onEvent: {
		"name":          {set: "With the name <{new}>"},
		"description":   {set: "Set the description to <{new}>"},
		"privacy_level": auditClosed,
		"status": {by: map[string]string{"1": "Set the status to <Scheduled>", "2": "Set the status to <Active>", "3": "Set the status to <Completed>",
			"4": "Set the status to <Canceled>"}},
		"entity_type": {by: map[string]string{"0": "Linked to <Nothing>", "1": "Linked with a <Stage>", "2": "Linked with a <Voice Channel>", "3": "Linked <externally>"}},
		"channel_id":  {set: "Set the channel to <{new}>", gone: "Removed the channel"},
		"location":    {set: "Set the location to <{new}>", gone: "Removed the location"},
		"image_hash":  {set: "Set the cover image", gone: "Removed the cover image"},
	},
	onMeeting: {
		"scheduled_start_time": {set: "Set the start time to <{new}>", gone: "Reset the start time"},
		"scheduled_end_time":   {set: "Set the start time to <{new}>", gone: "Reset the end time"},
		"is_canceled":          either("Canceled this event", "Restored this event"),
	},
	onThread: {
		"parent_id": {set: "In channel <{new}>", gone: "Was in channel <{old}>"},
		"name":      named("Set the name to <{new}>"),
		"archived":  either("Closed the thread", "Reopened the thread"),
		"locked":    either("Locked the thread, restricting it to only be opened by moderators", "Unlocked the thread, allowing it to be opened by non-moderators"),
		"invitable": either("Allowed non-moderators to add members to the thread", "Disallowed non-moderators from adding members to the thread"),
		"auto_archive_duration": {set: "Set auto hide duration to <{n|# minute|# minutes}>", changed: "Changed auto hide duration to <{n|# minute|# minutes}>",
			by: map[string]string{"0": "Removed auto hide duration"}},
		"rate_limit_per_user": auditSlow,
		"flags":               {set: "Updated thread properties"},
		"tag_add":             auditTags["tag_add"],
		"tag_delete":          auditTags["tag_delete"],
	},
	onAutoRule: {
		"name":                   {set: "Set the name to <{new}>"},
		"trigger_type":           {set: "Set the trigger type to <{new}>"},
		"event_type":             {set: "Set the event type to <{new}>"},
		"actions":                {set: "Set actions to <{new}>"},
		"enabled":                either("Enabled rule", "Disabled rule"),
		"exempt_roles":           {set: "Set exempt roles to <{new}>"},
		"exempt_channels":        {set: "Set exempt channels to <{new}>"},
		"trigger_metadata":       {set: "Set trigger metadata <{new}>"},
		"$add_keyword_filter":    {set: "added keywords <{new}>"},
		"$remove_keyword_filter": {set: "removed keywords <{new}>"},
		"$add_regex_patterns":    {set: "added regex patterns <{new}>"},
		"$remove_regex_patterns": {set: "removed regex patterns <{new}>"},
		"$add_allow_list":        {set: "added allow list keywords <{new}>"},
		"$remove_allow_list":     {set: "removed allow list keywords <{new}>"},
	},
	onSound: {
		"name":       named("With the name <{new}>"),
		"volume":     {set: "With the volume set to <{new}>", changed: "Changed the volume from <{old}> to <{new}>"},
		"emoji_name": {set: "With the emoji <{new}>", changed: "Changed the emoji from <{old}> to <{new}>", gone: "Removed the emoji <{old}>"},
	},
	onVoiceStatus: {"status": {set: "Set to <{new}>"}},
	onApplying: {
		"verification_enabled":    either("Enabled join settings", "Disabled join settings"),
		"manual_approval_enabled": either("Manual verification enabled", "Manual verification disabled"),
	},
	onProfile: {
		"description":          {set: "Updated server description"},
		"brand_color_primary":  {set: "Updated profile banner color"},
		"custom_banner_hash":   {set: "Updated profile banner"},
		"traits":               {set: "Updated profile traits"},
		"game_application_ids": {set: "Updated profile games played"},
		"visibility":           {set: "Updated profile visibility"},
		"server_tag":           {set: "Updated server tag to <{new}>", gone: "<Disabled> the server tag"},
	},
}

// auditRights are the permissions by their bits, in the words the log has
// for them, which are not those of a role's settings.
var auditRights = [...]string{
	0:  "Create Invite",
	1:  "Kick Members",
	2:  "Ban Members",
	3:  "Administrator",
	4:  "Manage Channels",
	5:  "Manage Server",
	6:  "Add Reactions",
	7:  "View Audit Log",
	8:  "Priority Speaker",
	9:  "Video",
	10: "View Channels",
	11: "Send Messages",
	12: "Send TTS Messages",
	13: "Manage Messages",
	14: "Embed Links",
	15: "Attach Files",
	16: "Read Message History",
	17: "Mention @everyone, @here, and All Roles",
	18: "Use External Emoji",
	19: "View Server Insights",
	20: "Connect",
	21: "Speak",
	22: "Mute Members",
	23: "Deafen Members",
	24: "Move Members",
	25: "Use Voice Activity",
	26: "Change Nickname",
	27: "Manage Nicknames",
	28: "Manage Roles",
	29: "Manage Webhooks",
	30: "Manage Expressions",
	31: "Use Application Commands",
	32: "Request to Speak",
	33: "Manage Events",
	34: "Manage Threads",
	35: "Create Public Threads",
	36: "Create Private Threads",
	37: "Use External Stickers",
	38: "Send Messages in Threads",
	39: "Use Activities",
	40: "Timeout Members",
	41: "View Server Subscription Insights",
	42: "Use Soundboard",
	43: "Create Expressions",
	44: "Create Events",
	45: "Use External Sounds",
	46: "Send Voice Messages",
	48: "Set Voice Channel Status",
	49: "Create Polls",
	50: "Use External Apps",
	51: "Pin Messages",
	52: "Bypass Slowmode",
}
