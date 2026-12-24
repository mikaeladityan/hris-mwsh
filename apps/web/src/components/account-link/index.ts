// Shared account-link components for the employee and user features (auth/ui.md → AA Open points). A feature may not
// import another feature, so the dialog, the confirms, and the state texts live here and take their calls as props.
export { AccountLinkDialog, type AccountLinkDialogProps, type AccountLinkStateRead } from "./account-link-dialog";
export { AccountLinkIssueFlow, AccountLinkVoidFlow, type AccountLinkIssueFlowProps, type AccountLinkVoidFlowProps } from "./flows";
export { AccountLinkReplaceConfirm, AccountLinkVoidConfirm } from "./confirms";
export { AccountStateBadge, AccountStateLine, ACCOUNT_STATE_LABELS } from "./account-state";
export { AccountLinkWhatsAppButton } from "./whatsapp-button";
export { accountStateLines, buildWhatsAppUrl, formatLinkDate, formatLinkDateTime } from "./account-link.format";
export { accountLinkErrorMessage, accountLinkVoidErrorMessage, isLostAnswer, isStateChanged } from "./account-link.messages";
export type { AccountLinkSubject } from "./account-link.messages";
