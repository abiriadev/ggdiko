package backend

// AuditActions are what an audit log can be read for, in the order Discord
// lists them.
var AuditActions = []AuditAction{
	{ID: 1, Name: "Update Server"},
	{ID: 10, Name: "Create Channel"},
	{ID: 11, Name: "Update Channel"},
	{ID: 12, Name: "Delete Channel"},
	{ID: 13, Name: "Create Channel Permissions"},
	{ID: 14, Name: "Update Channel Permissions"},
	{ID: 15, Name: "Delete Channel Permissions"},
	{ID: 16, Name: "Move Channel"},
	{ID: 20, Name: "Kick Member"},
	{ID: 21, Name: "Prune Members"},
	{ID: 22, Name: "Ban Member"},
	{ID: 23, Name: "Unban Member"},
	{ID: 24, Name: "Update Member"},
	{ID: 25, Name: "Update Member Roles"},
	{ID: 26, Name: "Move Member"},
	{ID: 27, Name: "Disconnect Member"},
	{ID: 28, Name: "Add Bot"},
	{ID: 110, Name: "Create Thread"},
	{ID: 111, Name: "Update Thread"},
	{ID: 112, Name: "Delete Thread"},
	{ID: 30, Name: "Create Role"},
	{ID: 31, Name: "Update Role"},
	{ID: 32, Name: "Delete Role"},
	{ID: 33, Name: "Move Role"},
	{ID: 163, Name: "Create Customization Question"},
	{ID: 164, Name: "Update Customization Question"},
	{ID: 165, Name: "Delete Customization Question"},
	{ID: 166, Name: "Create Onboarding"},
	{ID: 167, Name: "Update Onboarding"},
	{ID: 190, Name: "Create Server Guide"},
	{ID: 191, Name: "Update Server Guide"},
	{ID: 40, Name: "Create Invite"},
	{ID: 41, Name: "Update Invite"},
	{ID: 42, Name: "Delete Invite"},
	{ID: 50, Name: "Create Webhook"},
	{ID: 51, Name: "Update Webhook"},
	{ID: 52, Name: "Delete Webhook"},
	{ID: 60, Name: "Create Emoji"},
	{ID: 61, Name: "Update Emoji"},
	{ID: 62, Name: "Delete Emoji"},
	{ID: 72, Name: "Delete Messages"},
	{ID: 73, Name: "Bulk Delete Messages"},
	{ID: 74, Name: "Pin Message"},
	{ID: 75, Name: "Unpin Message"},
	{ID: 80, Name: "Create Integration"},
	{ID: 81, Name: "Update Integration"},
	{ID: 82, Name: "Delete Integration"},
	{ID: 90, Name: "Create Sticker"},
	{ID: 91, Name: "Update Sticker"},
	{ID: 92, Name: "Delete Sticker"},
	{ID: 83, Name: "Start Stage"},
	{ID: 84, Name: "Update Stage"},
	{ID: 85, Name: "End Stage"},
	{ID: 100, Name: "Create Event"},
	{ID: 101, Name: "Update Event"},
	{ID: 102, Name: "Cancel Event"},
	{ID: 121, Name: "Update Command Permissions"},
	{ID: 143, Name: "AutoMod Block Message"},
	{ID: 140, Name: "Create AutoMod Rule"},
	{ID: 141, Name: "Update AutoMod Rule"},
	{ID: 142, Name: "Cancel AutoMod Rule"},
	{ID: 171, Name: "Feature Item on Home"},
	{ID: 172, Name: "Remove Item from Home"},
	{ID: 130, Name: "Create Soundboard Sound"},
	{ID: 131, Name: "Update Soundboard Sound"},
	{ID: 132, Name: "Delete Soundboard Sound"},
	{ID: 192, Name: "Create Voice Channel Status"},
	{ID: 193, Name: "Delete Voice Channel Status"},
}

// AuditKind is whether an action, by Discord's number, changes, makes or
// ends something, and what.
func AuditKind(action int) (AuditAct, AuditTarget) {
	act := AuditChanged
	switch action {
	case 10, 13, 23, 28, 30, 40, 50, 60, 74, 80, 83, 90, 100, 110, 130, 140, 150, 163, 166, 171, 190, 192:
		act = AuditMade
	case 12, 15, 20, 21, 22, 27, 32, 42, 52, 62, 72, 73, 75, 82, 85, 92, 102, 112, 132, 142, 143, 165, 172, 193, 202:
		act = AuditEnded
	}
	switch a := action; {
	case a == 72:
		return act, AuditMessage
	case a >= 143 && a <= 146:
		return act, AuditBlocked
	case a == 1, a == 150, a == 151, a >= 211:
		return act, AuditServer
	case a >= 10 && a <= 16, a == 73, a == 192, a == 193:
		return act, AuditChannel
	case a >= 20 && a <= 28, a == 74, a == 75, a == 210:
		return act, AuditMember
	case a >= 30 && a <= 33:
		return act, AuditRole
	case a >= 40 && a <= 42:
		return act, AuditInvite
	case a >= 50 && a <= 52:
		return act, AuditWebhook
	case a >= 60 && a <= 62:
		return act, AuditEmoji
	case a >= 80 && a <= 82:
		return act, AuditIntegration
	case a >= 83 && a <= 85:
		return act, AuditStage
	case a >= 90 && a <= 92:
		return act, AuditSticker
	case a >= 100 && a <= 102, a >= 200 && a <= 202:
		return act, AuditEvent
	case a >= 110 && a <= 112:
		return act, AuditThread
	case a == 121:
		return act, AuditCommand
	case a >= 130 && a <= 132:
		return act, AuditSound
	case a >= 140 && a <= 142:
		return act, AuditAutoMod
	case a >= 163 && a <= 167, a == 190, a == 191:
		return act, AuditOnboarding
	case a == 171, a == 172:
		return act, AuditHome
	}
	return act, AuditAll
}
