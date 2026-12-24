// Names for the generated wire types of `@hris/contract` (ADR 0032 §3, §5). Every alias points at the generated type;
// a field change in `openapi.yaml` flows through here to the web at type check. This file declares no wire shape:
// do not write a field list here. A runtime Zod schema is for forms only (`@hris/shared`).
import type { components, paths } from "@hris/contract/api.gen";

export type Schema<K extends keyof components["schemas"]> = components["schemas"][K];

type Operation<P extends keyof paths, M extends keyof paths[P]> = NonNullable<paths[P][M]>;
/** The query of one operation, as the generated `parameters.query`. */
export type OperationQuery<P extends keyof paths, M extends keyof paths[P]> =
  Operation<P, M> extends { parameters: { query?: infer Q } } ? NonNullable<Q> : never;

/** The `data` of the 200 answer of one operation, for an answer that has no named schema. */
export type OperationData<P extends keyof paths, M extends keyof paths[P]> =
  Operation<P, M> extends { responses: { 200: { content: { "application/json": { data: infer D } } } } } ? D : never;

// ── Auth ──
export type RequestLoginDTO = Schema<"RequestLogin">;
export type ResponseAuthMeDTO = Schema<"ResponseAuthMe">;
export type RequestRefreshDTO = Schema<"RequestRefresh">;
export type AuthSessionDTO = Schema<"AuthSession">;

// ── Account links (auth, employee, and user share them) ──
export type RequestAuthLinkRedeemDTO = Schema<"RequestAuthLinkRedeem">;
export type ResponseAuthLinkRedeemDTO = Schema<"ResponseAuthLinkRedeem">;
export type RequestAccountLinkIssueDTO = Schema<"RequestAccountLinkIssue">;
export type ResponseAccountLinkIssuedDTO = Schema<"ResponseAccountLinkIssued">;
export type RequestAccountLinkEmployeeIdsDTO = Schema<"RequestAccountLinkEmployeeIds">;
export type ResponseAccountLinkBulkDTO = Schema<"ResponseAccountLinkBulk">;
export type ResponseAccountLinkBulkItemDTO = Schema<"ResponseAccountLinkBulkItem">;
export type ResponseAccountLinkPreviewDTO = Schema<"ResponseAccountLinkPreview">;
export type ResponseEmployeeSelectionDTO = OperationData<"/api/app/employee/employees/selection", "get">;
export type AccountLinkPurposeDTO = Schema<"AccountLinkPurpose">;
export type AccountLinkStateDTO = Schema<"AccountLinkState">;
export type AccountLinkSkipReasonDTO = Schema<"AccountLinkSkipReason">;
export type EmployeeAccountStateDTO = Schema<"EmployeeAccountState">;

// ── Activity log ──
export type LogActivity = Schema<"LogActivity">;
export type ResponseActivityLogDTO = Schema<"ResponseActivityLog">;
export type ResponseActivityLogListDTO = Schema<"ResponseActivityLogList">;

// ── Master ──
export type ResponseMasterUserDTO = Schema<"ResponseMasterUser">;
export type QueryMasterUserDTO = OperationQuery<"/api/app/master/users", "get">;

// ── Me ──
export type ResponseMeProfileDTO = Schema<"ResponseMeProfile">;
export type RequestMeProfileDTO = Schema<"RequestMeProfile">;
export type RequestMePasswordDTO = Schema<"RequestMePassword">;
export type RequestMeUsernameDTO = Schema<"RequestMeUsername">;
export type RequestUserUsernameDTO = Schema<"RequestUserUsername">;
export type RequestMeReauthDTO = Schema<"RequestMeReauth">;
export type ResponseMeReauthDTO = Schema<"ResponseMeReauth">;
export type ResponseMeSessionDTO = Schema<"ResponseMeSession">;
export type ResponseMeSessionListDTO = Schema<"ResponseMeSessionList">;
export type ResponseMeSessionsEndedDTO = Schema<"ResponseMeSessionsEnded">;
export type ResponsePhotoDTO = Schema<"ResponsePhoto">;
export type ResponseOkDTO = Schema<"OkResult">;
export type ResponseActAsStatusDTO = Schema<"ResponseActAsStatus">;
export type ResponseActAsTargetDTO = Schema<"ResponseActAsTarget">;
export type ResponseActAsTargetListDTO = Schema<"ResponseActAsTargetList">;
export type QueryActAsTargetDTO = OperationQuery<"/api/app/me/act-as/targets", "get">;
export type RequestActAsSessionStartDTO = Schema<"RequestActAsSessionStart">;
export type ResponseActAsSessionDTO = Schema<"ResponseActAsSession">;
export type ResponseActAsSessionEndDTO = Schema<"ResponseActAsSessionEnd">;
export type ResponseAddressItemDTO = Schema<"ResponseAddress">;
export type ResponseAddressListDTO = ResponseAddressItemDTO[];
export type RequestAddressUpdateDTO = Schema<"RequestAddressUpdate">;
export type ResponseNotificationDTO = Schema<"ResponseNotification">;
export type ResponseNotificationListDTO = Schema<"ResponseNotificationList">;
export type ResponseNotificationUnreadCountDTO = Schema<"ResponseNotificationUnreadCount">;
export type QueryNotificationDTO = OperationQuery<"/api/app/me/notifications", "get">;
export type ResponsePushConfigDTO = Schema<"ResponsePushConfig">;
export type RequestPushSubscriptionDTO = Schema<"RequestPushSubscription">;
export type ResponsePushSubscriptionDTO = Schema<"ResponsePushSubscription">;
export type ResponsePushSubscriptionDeletedDTO = Schema<"ResponsePushSubscriptionDeleted">;
export type ResponseSignatureDTO =Schema<"ResponseSignature">;

// ── User ──
export type ResponseUserDTO = Schema<"ResponseUser">;
export type ResponseUserListItemDTO = Schema<"ResponseUserListItem">;
export type ResponseUserListDTO = Schema<"ResponseUserList">;
export type ResponseRoleOptionDTO = Schema<"ResponseRoleOption">;
export type RequestUserCreateDTO = Schema<"RequestUserCreate">;
export type RequestUserProfileDTO = Schema<"RequestUserProfile">;
export type RequestUserRoleDTO = Schema<"RequestUserRole">;
export type RequestUserStatusDTO = Schema<"RequestUserStatus">;
export type RequestUserPasswordDTO = Schema<"RequestUserPassword">;
export type ResponseActAsGrantDTO = Schema<"ResponseActAsGrant">;
export type RequestActAsGrantDTO = Schema<"RequestActAsGrant">;

// ── RBAC ──
export type ResponseDivisionDTO = Schema<"ResponseDivision">;
export type ResponseDivisionListDTO = Schema<"ResponseDivisionList">;
export type ResponseDivisionTreeRoleDTO = Schema<"ResponseDivisionTreeRole">;
export type ResponseDivisionTreeNodeDTO = Schema<"ResponseDivisionTreeNode">;
export type RequestDivisionDTO = Schema<"RequestDivision">;
export type RequestDivisionUpdateDTO = Schema<"RequestDivisionUpdate">;
export type QueryDivisionDTO = OperationQuery<"/api/app/rbac/divisions", "get">;
export type ResponsePositionDTO = Schema<"ResponsePosition">;
export type RequestPositionDTO = Schema<"RequestPosition">;
export type RequestPositionUpdateDTO = Schema<"RequestPositionUpdate">;
export type RequestPositionOrderDTO = Schema<"RequestPositionOrder">;
export type QueryPositionDTO = OperationQuery<"/api/app/rbac/positions", "get">;
export type ResponseRoleDTO = Schema<"ResponseRole">;
export type ResponseRoleListDTO = Schema<"ResponseRoleList">;
export type RequestRoleDTO = Schema<"RequestRole">;
export type RequestRolePermissionDTO = Schema<"RequestRolePermission">;
export type QueryRoleDTO = OperationQuery<"/api/app/rbac/roles", "get">;
export type ResponsePermissionItemDTO = Schema<"ResponsePermissionItem">;
export type ResponseRbacAccountDTO = Schema<"ResponseRbacAccount">;
export type ResponseRbacAccountListDTO = Schema<"ResponseRbacAccountList">;
export type RequestRbacAccountRoleDTO = Schema<"RequestRbacAccountRole">;
export type QueryRbacAccountDTO = OperationQuery<"/api/app/rbac/accounts", "get">;

// ── RBAC company access (ADR 0035) ──
export type ResponseRbacAccountCompaniesDTO = Schema<"ResponseRbacAccountCompanies">;
export type RequestRbacAccountCompaniesDTO = Schema<"RequestRbacAccountCompanies">;

// ── Settings: catalog and versions ──
export type ResponseSettingsParameterDTO = Schema<"ResponseSettingsParameter">;
export type ResponseSettingsParameterListDTO = Schema<"ResponseSettingsParameterList">;
export type ResponseSettingsParameterDetailDTO = Schema<"ResponseSettingsParameterDetail">;
export type ResponseSettingsVersionDTO = Schema<"ResponseSettingsVersion">;
export type ResponseSettingsVersionListDTO = Schema<"ResponseSettingsVersionList">;
export type RequestSettingsVersionDTO = Schema<"RequestSettingsVersion">;
export type RequestSettingsVersionCancelDTO = Schema<"RequestSettingsVersionCancel">;
export type ResponseSettingsImpactDTO = Schema<"ResponseSettingsImpact">;
export type ResponseSettingsHistoryDTO = Schema<"ResponseSettingsHistory">;
export type ResponseSettingsHistoryListDTO = Schema<"ResponseSettingsHistoryList">;
export type QuerySettingsParameterDTO = OperationQuery<"/api/app/settings/parameters", "get">;
export type QuerySettingsVersionDTO = OperationQuery<"/api/app/settings/parameters/{key}/versions", "get">;
export type QuerySettingsImpactDTO = OperationQuery<"/api/app/settings/parameters/{key}/impact", "get">;
export type QuerySettingsHistoryDTO = OperationQuery<"/api/app/settings/history", "get">;

// ── Settings: pending changes ──
export type ResponseSettingsChangeDTO = Schema<"ResponseSettingsChange">;
export type ResponseSettingsChangeListDTO = Schema<"ResponseSettingsChangeList">;
export type ResponseSettingsChangeDetailDTO = Schema<"ResponseSettingsChangeDetail">;
export type RequestSettingsChangeApproveDTO = Schema<"RequestSettingsChangeApprove">;
export type RequestSettingsChangeRejectDTO = Schema<"RequestSettingsChangeReject">;
export type QuerySettingsChangeDTO = OperationQuery<"/api/app/settings/changes", "get">;

// ── Settings: workflows and templates ──
export type ResponseSettingsWorkflowDTO = Schema<"ResponseSettingsWorkflow">;
export type ResponseSettingsWorkflowListDTO = Schema<"ResponseSettingsWorkflowList">;
export type ResponseSettingsWorkflowDetailDTO = Schema<"ResponseSettingsWorkflowDetail">;
export type ResponseSettingsWorkflowVersionListDTO = Schema<"ResponseSettingsWorkflowVersionList">;
export type ResponseSettingsWorkflowVersionDetailDTO = Schema<"ResponseSettingsWorkflowVersionDetail">;
export type RequestSettingsWorkflowVersionDTO = Schema<"RequestSettingsWorkflowVersion">;
export type QuerySettingsWorkflowDTO = OperationQuery<"/api/app/settings/workflows", "get">;
export type QuerySettingsWorkflowVersionDTO = OperationQuery<"/api/app/settings/workflows/{key}/versions", "get">;
export type ResponseSettingsTemplateDTO = Schema<"ResponseSettingsTemplate">;
export type ResponseSettingsTemplateListDTO = Schema<"ResponseSettingsTemplateList">;
export type ResponseSettingsTemplateDetailDTO = Schema<"ResponseSettingsTemplateDetail">;
export type ResponseSettingsTemplateVersionListDTO = Schema<"ResponseSettingsTemplateVersionList">;
export type RequestSettingsTemplateVersionDTO = Schema<"RequestSettingsTemplateVersion">;
export type QuerySettingsTemplateDTO = OperationQuery<"/api/app/settings/templates", "get">;
export type QuerySettingsTemplateVersionDTO = OperationQuery<"/api/app/settings/templates/{key}/versions", "get">;

// ── Settings: master data ──
export type ResponseSettingsCompanyDTO = Schema<"ResponseSettingsCompany">;
export type ResponseSettingsCompanyListDTO = Schema<"ResponseSettingsCompanyList">;
export type RequestSettingsCompanyCreateDTO = Schema<"RequestSettingsCompanyCreate">;
export type RequestSettingsCompanyUpdateDTO = Schema<"RequestSettingsCompanyUpdate">;
export type QuerySettingsCompanyDTO = OperationQuery<"/api/app/settings/companies", "get">;
export type ResponseSettingsLocationDTO = Schema<"ResponseSettingsLocation">;
export type ResponseSettingsLocationListDTO = Schema<"ResponseSettingsLocationList">;
export type RequestSettingsLocationCreateDTO = Schema<"RequestSettingsLocationCreate">;
export type RequestSettingsLocationUpdateDTO = Schema<"RequestSettingsLocationUpdate">;
export type QuerySettingsLocationDTO = OperationQuery<"/api/app/settings/locations", "get">;
export type ResponseSettingsReferenceItemDTO = Schema<"ResponseSettingsReferenceItem">;
export type ResponseSettingsReferenceItemListDTO = Schema<"ResponseSettingsReferenceItemList">;
export type RequestSettingsReferenceItemCreateDTO = Schema<"RequestSettingsReferenceItemCreate">;
export type RequestSettingsReferenceItemUpdateDTO = Schema<"RequestSettingsReferenceItemUpdate">;
export type QuerySettingsReferenceItemDTO = OperationQuery<"/api/app/settings/reference-lists/{kind}/items", "get">;

// ── Settings: scope targets and lookups ──
export type ResponseSettingsScopeTargetListDTO = Schema<"ResponseSettingsScopeTargetList">;
export type QuerySettingsScopeTargetDTO = OperationQuery<"/api/app/settings/scope-targets", "get">;
export type ResponseSettingsLookupListDTO = Schema<"ResponseSettingsLookupList">;
export type QuerySettingsLookupCompanyDTO = OperationQuery<"/api/app/settings/lookups/companies", "get">;
export type QuerySettingsLookupLocationDTO = OperationQuery<"/api/app/settings/lookups/locations", "get">;
export type QuerySettingsLookupReferenceItemDTO = OperationQuery<"/api/app/settings/lookups/reference-lists/{kind}", "get">;

// ── Calendar ──
export type ResponseCalendarListItemDTO = Schema<"ResponseCalendarListItem">;
export type ResponseCalendarListDTO = Schema<"ResponseCalendarList">;
export type ResponseCalendarDTO = Schema<"ResponseCalendar">;
export type RequestCalendarCreateDTO = Schema<"RequestCalendarCreate">;
export type RequestCalendarUpdateDTO = Schema<"RequestCalendarUpdate">;
export type QueryCalendarListDTO = OperationQuery<"/api/app/calendar/calendars", "get">;
export type ResponseCalendarEntryDTO = Schema<"ResponseCalendarEntry">;
export type ResponseCalendarEntryListDTO = Schema<"ResponseCalendarEntryList">;
export type QueryCalendarEntryDTO = OperationQuery<"/api/app/calendar/calendars/{id}/entries", "get">;
export type ResponseCalendarAssignmentDTO = Schema<"ResponseCalendarAssignment">;
export type ResponseCalendarAssignmentListDTO = Schema<"ResponseCalendarAssignmentList">;
export type RequestLocationAssignmentCreateDTO = Schema<"RequestLocationAssignmentCreate">;
export type ResponseCalendarChangeListItemDTO = Schema<"ResponseCalendarChangeListItem">;
export type ResponseCalendarChangeListDTO = Schema<"ResponseCalendarChangeList">;
export type ResponseCalendarChangeDTO = Schema<"ResponseCalendarChange">;
export type ResponseCalendarChangeItemDTO = Schema<"ResponseCalendarChangeItem">;
export type ResponseCalendarChangeStepDTO = Schema<"ResponseCalendarChangeStep">;
export type RequestCalendarChangeCreateDTO = Schema<"RequestCalendarChangeCreate">;
export type RequestCalendarChangeItemDTO = Schema<"RequestCalendarChangeItem">;
export type RequestCalendarChangeRejectDTO = Schema<"RequestCalendarChangeReject">;
export type QueryCalendarChangeListDTO = OperationQuery<"/api/app/calendar/changes", "get">;
export type ResponseCalendarSourceStatusDTO = Schema<"ResponseCalendarSourceStatus">;
export type ResponseCalendarSourceRunDTO = Schema<"ResponseCalendarSourceRun">;
export type ResponseCalendarSourceRunListDTO = Schema<"ResponseCalendarSourceRunList">;
export type ResponseCalendarSourceDayListDTO = Schema<"ResponseCalendarSourceDayList">;
export type QueryCalendarSourceDayDTO = OperationQuery<"/api/app/calendar/source/days", "get">;
export type CalendarImportColumnDTO = Schema<"CalendarImportColumn">;
export type RequestCalendarImportExecuteDTO = Schema<"RequestCalendarImportExecute">;
export type ResponseCalendarEntryImportConfigDTO = Schema<"ResponseCalendarEntryImportConfig">;
export type ResponseCalendarSourceImportConfigDTO = Schema<"ResponseCalendarSourceImportConfig">;
export type EntryImportGroupDTO = Schema<"EntryImportGroup">;
export type EntryImportPreviewDTO = Schema<"EntryImportPreview">;
export type EntryImportRequestDTO = Schema<"EntryImportRequest">;
export type EntryImportResultDTO = Schema<"EntryImportResult">;
export type EntryImportIssueCodeDTO = Schema<"EntryImportIssueCode">;
export type SourceImportYearDTO = Schema<"SourceImportYear">;
export type SourceImportPreviewDTO = Schema<"SourceImportPreview">;
export type SourceImportResultDTO = Schema<"SourceImportResult">;
export type SourceImportIssueCodeDTO = Schema<"SourceImportIssueCode">;

// ── Privacy notice (HR and reviewers) ──
export type ResponsePrivacyNoticeVersionListItemDTO = Schema<"ResponsePrivacyNoticeVersionListItem">;
export type ResponsePrivacyNoticeVersionListDTO = Schema<"ResponsePrivacyNoticeVersionList">;
export type ResponsePrivacyNoticeVersionDTO = Schema<"ResponsePrivacyNoticeVersion">;
export type ResponsePrivacyNoticeStepDTO = Schema<"ResponsePrivacyNoticeStep">;
export type ResponsePrivacyNoticeHistoryDTO = Schema<"ResponsePrivacyNoticeHistory">;
export type RequestPrivacyNoticeVersionCreateDTO = Schema<"RequestPrivacyNoticeVersionCreate">;
export type RequestPrivacyNoticeVersionUpdateDTO = Schema<"RequestPrivacyNoticeVersionUpdate">;
export type RequestPrivacyNoticeSubmitDTO = Schema<"RequestPrivacyNoticeSubmit">;
export type RequestPrivacyNoticeRejectDTO = Schema<"RequestPrivacyNoticeReject">;
export type QueryPrivacyNoticeVersionListDTO = OperationQuery<"/api/app/privacy-notice/versions", "get">;

// ── Privacy notice (employee self-service) ──
export type ResponseMePrivacyNoticeDTO = Schema<"ResponseMePrivacyNotice">;
export type RequestMePrivacyNoticeAcknowledgementDTO = Schema<"RequestMePrivacyNoticeAcknowledgement">;
export type ResponseMePrivacyNoticeAcknowledgementDTO = Schema<"ResponseMePrivacyNoticeAcknowledgement">;

// ── Employee ──
export type RequestEmployeeCreateDTO = Schema<"RequestEmployeeCreate">;
export type RequestEmployeeUpdateDTO = Schema<"RequestEmployeeUpdate">;
export type RequestEmployeeStatusChangeDTO = Schema<"RequestEmployeeStatusChange">;
export type ResponseEmployeeListItemDTO = Schema<"ResponseEmployeeListItem">;
export type ResponseEmployeeListDTO = Schema<"ResponseEmployeeList">;
export type ResponseEmployeeDTO = Schema<"ResponseEmployee">;
export type ResponseEmployeeStatusHistoryItemDTO = Schema<"ResponseEmployeeStatusHistoryItem">;
export type ResponseEmployeeStatusHistoryDTO = Schema<"ResponseEmployeeStatusHistory">;
export type ResponseEmployeeFormConfigDTO = Schema<"ResponseEmployeeFormConfig">;
export type RequestEmployeeAccountEmailDTO = Schema<"RequestEmployeeAccountEmail">;
export type ResponseEmployeeSensitiveDTO = Schema<"ResponseEmployeeSensitive">;
export type QueryEmployeeListDTO = OperationQuery<"/api/app/employee/employees", "get">;

// ── Employee import ──
export type RequestEmployeeImportUploadDTO = Schema<"RequestEmployeeImportUpload">;
export type RequestEmployeeImportSubmitDTO = Schema<"RequestEmployeeImportSubmit">;
export type RequestEmployeeImportApproveDTO = Schema<"RequestEmployeeImportApprove">;
export type RequestEmployeeImportRejectDTO = Schema<"RequestEmployeeImportReject">;
export type ResponseEmployeeImportConfigDTO = Schema<"ResponseEmployeeImportConfig">;
export type ResponseEmployeeImportBatchDTO = Schema<"ResponseEmployeeImportBatch">;
export type ResponseEmployeeImportBatchListDTO = Schema<"ResponseEmployeeImportBatchList">;
export type ResponseEmployeeImportNewObjectDTO = Schema<"ResponseEmployeeImportNewObject">;
export type ResponseEmployeeImportRowDTO = Schema<"ResponseEmployeeImportRow">;
export type ResponseEmployeeImportRowListDTO = Schema<"ResponseEmployeeImportRowList">;
export type EmployeeImportIssueCodeDTO = Schema<"EmployeeImportIssueCode">;
export type EmployeeImportIssueSeverityDTO = Schema<"EmployeeImportIssueSeverity">;
export type QueryEmployeeImportBatchListDTO = OperationQuery<"/api/app/employee/import/batches", "get">;
export type QueryEmployeeImportRowListDTO = OperationQuery<"/api/app/employee/import/batches/{id}/rows", "get">;

// ── Organization ──
export type RequestAssignmentCreateDTO = Schema<"RequestAssignmentCreate">;
export type RequestAssignmentCancelDTO = Schema<"RequestAssignmentCancel">;
export type ResponseAssignmentDTO = Schema<"ResponseAssignment">;
export type ResponseAssignmentListDTO = Schema<"ResponseAssignmentList">;
export type QueryAssignmentListDTO = OperationQuery<"/api/app/organization/employees/{id}/assignments", "get">;
export type RequestContractCreateDTO = Schema<"RequestContractCreate">;
export type RequestContractCancelDTO = Schema<"RequestContractCancel">;
export type ResponseContractDTO = Schema<"ResponseContract">;
export type ResponseContractListDTO = Schema<"ResponseContractList">;
export type ResponseExpiringContractDTO = Schema<"ResponseExpiringContract">;
export type ResponseExpiringContractListDTO = Schema<"ResponseExpiringContractList">;
export type QueryExpiringContractDTO = OperationQuery<"/api/app/organization/contracts/expiring", "get">;
export type RequestContractTypeCreateDTO = Schema<"RequestContractTypeCreate">;
export type RequestContractTypeUpdateDTO = Schema<"RequestContractTypeUpdate">;
export type ResponseContractTypeDTO = Schema<"ResponseContractType">;
export type ResponseContractTypeListDTO = Schema<"ResponseContractTypeList">;
export type ResponseOrganizationLookupItemDTO = Schema<"ResponseOrganizationLookupItem">;
export type ResponseOrganizationLookupListDTO = Schema<"ResponseOrganizationLookupList">;

// ── Master data import (docs/plans/2026-12-23-master-data-import.md) ──
export type SettingsImportListDTO = Schema<"SettingsImportList">;
export type SettingsImportModeDTO = Schema<"SettingsImportMode">;
export type RequestSettingsImportExecuteDTO = Schema<"RequestSettingsImportExecute">;
export type ResponseSettingsImportPreviewDTO = Schema<"ResponseSettingsImportPreview">;
export type ResponseSettingsImportRunResultDTO = Schema<"ResponseSettingsImportRunResult">;
export type ResponseSettingsImportStatusDTO = Schema<"ResponseSettingsImportStatus">;
export type OrganizationImportModeDTO = Schema<"OrganizationImportMode">;
export type RequestOrganizationImportExecuteDTO = Schema<"RequestOrganizationImportExecute">;
export type ResponseOrganizationImportPreviewDTO = Schema<"ResponseOrganizationImportPreview">;
export type ResponseOrganizationImportRunResultDTO = Schema<"ResponseOrganizationImportRunResult">;
export type ResponseOrganizationImportStatusDTO = Schema<"ResponseOrganizationImportStatus">;
export type RequestRbacImportExecuteDTO = Schema<"RequestRbacImportExecute">;
export type ResponseRbacImportPreviewDTO = Schema<"ResponseRbacImportPreview">;
export type ResponseRbacImportRunResultDTO = Schema<"ResponseRbacImportRunResult">;
export type ResponseRbacImportStatusDTO = Schema<"ResponseRbacImportStatus">;

// ── Schedule ──
export type SchedulePatternTypeDTO = Schema<"SchedulePatternType">;
export type ScheduleTargetLevelDTO = Schema<"ScheduleTargetLevel">;
export type ScheduleRosterStatusDTO = Schema<"ScheduleRosterStatus">;
export type ScheduleRevisionKindDTO = Schema<"ScheduleRevisionKind">;
export type ScheduleRuleCodeDTO = Schema<"ScheduleRuleCode">;
export type ScheduleSeverityDTO = Schema<"ScheduleSeverity">;
export type SchedulePlanStatusDTO = Schema<"SchedulePlanStatus">;
export type SchedulePlanReasonDTO = Schema<"SchedulePlanReason">;
export type ScheduleValidityStatusDTO = Schema<"ScheduleValidityStatus">;
export type ScheduleCalendarEffectDTO = Schema<"ScheduleCalendarEffect">;
export type ScheduleCellKindDTO = Schema<"ScheduleCellKind">;
export type ScheduleWorkModeDTO = Schema<"ScheduleWorkMode">;
export type ScheduleWorkModeSourceDTO = Schema<"ScheduleWorkModeSource">;
export type ScheduleArrangementRuleDTO = Schema<"ScheduleArrangementRule">;
export type ScheduleScopeVersionDTO = Schema<"ScheduleScopeVersion">;
export type ScheduleScopeEmployeeVersionDTO = Schema<"ScheduleScopeEmployeeVersion">;
export type ScheduleScopePeriodVersionDTO = Schema<"ScheduleScopePeriodVersion">;
export type ScheduleBoardEmployeeDTO = Schema<"ScheduleBoardEmployee">;
export type ScheduleBulkSkipReasonDTO = Schema<"ScheduleBulkSkipReason">;
export type ScheduleBulkSkippedCellDTO = Schema<"ScheduleBulkSkippedCell">;
export type ScheduleCycleCellDTO = Schema<"ScheduleCycleCell">;
export type ScheduleSkipReasonDTO = Schema<"ScheduleSkipReason">;
export type ScheduleSkippedEntryDTO = Schema<"ScheduleSkippedEntry">;
export type ScheduleDayDTO = Schema<"ScheduleDay">;
export type ScheduleShiftInputDTO = Schema<"ScheduleShiftInput">;
export type ScheduleShiftDTO = Schema<"ScheduleShift">;
export type ScheduleVersionDTO = Schema<"ScheduleVersion">;
export type ScheduleCellValueDTO = Schema<"ScheduleCellValue">;
export type ScheduleEntryInputDTO = Schema<"ScheduleEntryInput">;
export type ScheduleEntryDTO = Schema<"ScheduleEntry">;
export type ScheduleFindingDTO = Schema<"ScheduleFinding">;
export type ScheduleWarnReasonDTO = Schema<"ScheduleWarnReason">;
export type ScheduleCalendarDayDTO = Schema<"ScheduleCalendarDay">;
export type ScheduleRevisionItemDTO = Schema<"ScheduleRevisionItem">;
export type SchedulePlannedWorkDTO = Schema<"SchedulePlannedWork">;
export type RequestSchedulePatternCreateDTO = Schema<"RequestSchedulePatternCreate">;
export type RequestSchedulePatternUpdateDTO = Schema<"RequestSchedulePatternUpdate">;
export type RequestScheduleVersionCreateDTO = Schema<"RequestScheduleVersionCreate">;
export type RequestScheduleVersionUpdateDTO = Schema<"RequestScheduleVersionUpdate">;
export type RequestScheduleVersionCancelDTO = Schema<"RequestScheduleVersionCancel">;
export type ResponseSchedulePatternDTO = Schema<"ResponseSchedulePattern">;
export type ResponseSchedulePatternListItemDTO = Schema<"ResponseSchedulePatternListItem">;
export type ResponseSchedulePatternListDTO = Schema<"ResponseSchedulePatternList">;
export type QuerySchedulePatternListDTO = OperationQuery<"/api/app/schedule/patterns", "get">;
export type RequestScheduleAssignmentCreateDTO = Schema<"RequestScheduleAssignmentCreate">;
export type RequestScheduleAssignmentEndDTO = Schema<"RequestScheduleAssignmentEnd">;
export type RequestScheduleAssignmentCancelDTO = Schema<"RequestScheduleAssignmentCancel">;
export type ResponseScheduleAssignmentDTO = Schema<"ResponseScheduleAssignment">;
export type ResponseScheduleAssignmentListDTO = Schema<"ResponseScheduleAssignmentList">;
export type QueryScheduleAssignmentListDTO = OperationQuery<"/api/app/schedule/assignments", "get">;
export type ResponseScheduleAssignmentImportConfigDTO = Schema<"ResponseScheduleAssignmentImportConfig">;
export type ScheduleAssignmentImportColumnDTO = Schema<"ScheduleAssignmentImportColumn">;
export type ScheduleAssignmentImportHeaderDTO = Schema<"ScheduleAssignmentImportHeader">;
export type ScheduleAssignmentImportIssueCodeDTO = Schema<"ScheduleAssignmentImportIssueCode">;
export type ScheduleAssignmentImportPreviewDTO = Schema<"ScheduleAssignmentImportPreview">;
export type ScheduleAssignmentImportResultDTO = Schema<"ScheduleAssignmentImportResult">;
export type RequestScheduleAssignmentImportExecuteDTO = Schema<"RequestScheduleAssignmentImportExecute">;
export type ResponseScheduleEmployeeLookupItemDTO = Schema<"ResponseScheduleEmployeeLookupItem">;
export type ResponseScheduleEmployeeLookupListDTO = Schema<"ResponseScheduleEmployeeLookupList">;
export type QueryScheduleEmployeeLookupDTO = OperationQuery<"/api/app/schedule/lookups/employees", "get">;
export type RequestScheduleRosterCreateDTO = Schema<"RequestScheduleRosterCreate">;
export type RequestScheduleEntriesSaveDTO = Schema<"RequestScheduleEntriesSave">;
export type RequestScheduleBulkFillDTO = Schema<"RequestScheduleBulkFill">;
export type RequestScheduleRosterCopyPreviousDTO = Schema<"RequestScheduleRosterCopyPrevious">;
export type RequestScheduleRosterSubmitDTO = Schema<"RequestScheduleRosterSubmit">;
export type RequestScheduleRosterReturnDTO = Schema<"RequestScheduleRosterReturn">;
export type RequestScheduleRosterRevisionDTO = Schema<"RequestScheduleRosterRevision">;
export type RequestScheduleRosterCorrectionDTO = Schema<"RequestScheduleRosterCorrection">;
export type ResponseScheduleRosterDTO = Schema<"ResponseScheduleRoster">;
export type ResponseScheduleRosterListItemDTO = Schema<"ResponseScheduleRosterListItem">;
export type ResponseScheduleRosterListDTO = Schema<"ResponseScheduleRosterList">;
export type ResponseScheduleRosterStateDTO = Schema<"ResponseScheduleRosterState">;
export type ResponseScheduleEntriesSavedDTO = Schema<"ResponseScheduleEntriesSaved">;
export type ResponseScheduleBulkFillDTO = Schema<"ResponseScheduleBulkFill">;
export type ResponseScheduleEmployeeCandidateListDTO = Schema<"ResponseScheduleEmployeeCandidateList">;
export type QueryScheduleRosterListDTO = OperationQuery<"/api/app/schedule/rosters", "get">;
export type QueryScheduleRosterDetailDTO = OperationQuery<"/api/app/schedule/rosters/{id}", "get">;
export type QueryScheduleRosterCandidateDTO = OperationQuery<"/api/app/schedule/rosters/{id}/candidates", "get">;
export type ResponseScheduleBoardDTO = Schema<"ResponseScheduleBoard">;
export type ResponseScheduleStartDateDTO = Schema<"ResponseScheduleStartDate">;
export type ResponseSchedulePatternDefaultsDTO = Schema<"ResponseSchedulePatternDefaults">;
export type RequestScheduleCycleCreateDTO = Schema<"RequestScheduleCycleCreate">;
export type RequestScheduleCycleReplaceDTO = Schema<"RequestScheduleCycleReplace">;
export type RequestScheduleCycleUpdateDTO = Schema<"RequestScheduleCycleUpdate">;
export type ResponseScheduleCycleDTO = Schema<"ResponseScheduleCycle">;
export type ResponseScheduleCycleCellDTO = Schema<"ResponseScheduleCycleCell">;
export type ResponseScheduleCycleListItemDTO = Schema<"ResponseScheduleCycleListItem">;
export type ResponseScheduleCycleListDTO = Schema<"ResponseScheduleCycleList">;
export type QueryScheduleCycleListDTO = OperationQuery<"/api/app/schedule/cycles", "get">;
export type QueryScheduleRosterBoardDTO = OperationQuery<"/api/app/schedule/rosters/board", "get">;
export type QueryScheduleStartDateDTO = OperationQuery<"/api/app/schedule/lookups/start-date", "get">;
export type ResponseMeScheduleDTO = Schema<"ResponseMeSchedule">;
export type ResponseMeScheduleDayDTO = Schema<"ResponseMeScheduleDay">;
export type QueryMeScheduleDTO = OperationQuery<"/api/app/me/schedule", "get">;
// ── Announcement (HR side; the employee side adds its aliases in part B) ──
export type AnnouncementVersionStatus = Schema<"AnnouncementVersionStatus">;
export type ResponseAnnouncementAudienceSummaryDTO = Schema<"ResponseAnnouncementAudienceSummary">;
export type ResponseAnnouncementListItemDTO =Schema<"ResponseAnnouncementListItem">;
export type ResponseAnnouncementListDTO = Schema<"ResponseAnnouncementList">;
export type RequestAnnouncementCreateDTO = Schema<"RequestAnnouncementCreate">;
export type RequestAnnouncementUpdateDTO = Schema<"RequestAnnouncementUpdate">;
export type RequestAnnouncementPublishDTO = Schema<"RequestAnnouncementPublish">;
export type RequestAnnouncementScheduleDTO = Schema<"RequestAnnouncementSchedule">;
export type RequestAnnouncementExpireDTO = Schema<"RequestAnnouncementExpire">;
export type RequestAnnouncementArchiveDTO = Schema<"RequestAnnouncementArchive">;
export type ResponseAnnouncementDTO = Schema<"ResponseAnnouncement">;
export type ResponseAnnouncementVersionDTO = Schema<"ResponseAnnouncementVersion">;
export type ResponseAnnouncementRecipientListDTO = Schema<"ResponseAnnouncementRecipientList">;
export type ResponseAnnouncementRecipientDTO = Schema<"ResponseAnnouncementRecipient">;
export type ResponseAnnouncementVersionSummaryDTO = Schema<"ResponseAnnouncementVersionSummary">;
export type ResponseAnnouncementAudienceCountDTO = Schema<"ResponseAnnouncementAudienceCount">;
export type ResponseAnnouncementEmployeeLookupDTO = Schema<"ResponseAnnouncementEmployeeLookup">;
export type ResponseAnnouncementFormConfigDTO = Schema<"ResponseAnnouncementFormConfig">;
// Employee side (self-service, `me` module).
export type ResponseOwnAnnouncementItemDTO = Schema<"ResponseOwnAnnouncementItem">;
export type ResponseOwnAnnouncementListDTO = Schema<"ResponseOwnAnnouncementList">;
export type ResponseOwnAnnouncementDTO = Schema<"ResponseOwnAnnouncement">;
export type RequestAnnouncementAcknowledgeDTO = Schema<"RequestAnnouncementAcknowledge">;
export type ResponseAnnouncementAcknowledgementDTO = Schema<"ResponseAnnouncementAcknowledgement">;
export type QueryOwnAnnouncementListDTO = OperationQuery<"/api/app/me/announcements", "get">;
export type QueryAnnouncementAudienceCountDTO = OperationQuery<"/api/app/announcement/audience-count", "get">;
export type QueryAnnouncementEmployeeLookupDTO = OperationQuery<"/api/app/announcement/employee-lookup", "get">;
// ── Attendance (employee self-service) ──
export type AttendancePunchKindDTO = Schema<"AttendancePunchKind">;
export type AttendanceDailyStatusDTO = Schema<"AttendanceDailyStatus">;
export type AttendanceZoneResultDTO = Schema<"AttendanceZoneResult">;
export type AttendanceZoneStateDTO = Schema<"AttendanceZoneState">;
export type AttendancePeriodStateDTO = Schema<"AttendancePeriodState">;
export type AttendanceNextActionKindDTO = Schema<"AttendanceNextActionKind">;
export type AttendanceNextActionReasonDTO = Schema<"AttendanceNextActionReason">;
export type AttendancePeriodDTO = Schema<"AttendancePeriod">;
export type AttendanceNextActionDTO = Schema<"AttendanceNextAction">;
export type AttendanceBreakStateDTO = Schema<"AttendanceBreakState">;
export type ResponseAttendanceTodayDTO = Schema<"ResponseAttendanceToday">;
export type ResponseAttendanceChallengeDTO = Schema<"ResponseAttendanceChallenge">;
export type RequestAttendancePunchDTO = Schema<"RequestAttendancePunch">;
export type ResponseAttendancePunchDTO = Schema<"ResponseAttendancePunch">;
export type RequestAttendanceBreakDTO = Schema<"RequestAttendanceBreak">;
export type ResponseAttendanceBreakDTO = Schema<"ResponseAttendanceBreak">;
export type AttendanceMyHistoryPeriodDTO = Schema<"AttendanceMyHistoryPeriod">;
export type AttendanceMyHistoryDayDTO = Schema<"AttendanceMyHistoryDay">;
export type ResponseAttendanceMyHistoryDTO = Schema<"ResponseAttendanceMyHistory">;
export type QueryAttendanceMyHistoryDTO = OperationQuery<"/api/app/attendance/me/history", "get">;
export type AttendanceEvidenceItemDTO = Schema<"AttendanceEvidenceItem">;
export type ResponseAttendanceEvidenceDTO = Schema<"ResponseAttendanceEvidence">;
// ── Attendance (HR and managers) ──
export type AttendanceFlagDTO = Schema<"AttendanceFlag">;
export type AttendanceAnomalyKindDTO = Schema<"AttendanceAnomalyKind">;
export type AttendanceCorrectionTargetDTO = Schema<"AttendanceCorrectionTarget">;
export type AttendanceCorrectableTargetDTO = Schema<"AttendanceCorrectableTarget">;
export type AttendanceCorrectionSourceDTO = Schema<"AttendanceCorrectionSource">;
export type AttendanceRequestKindDTO = Schema<"AttendanceRequestKind">;
export type AttendanceVersionStateDTO = Schema<"AttendanceVersionState">;
export type AttendanceExceptionStatusDTO = Schema<"AttendanceExceptionStatus">;
export type AttendanceRecordRowDTO = Schema<"AttendanceRecordRow">;
export type ResponseAttendanceRecordListDTO = Schema<"ResponseAttendanceRecordList">;
export type ResponseAttendanceRecordDetailDTO = Schema<"ResponseAttendanceRecordDetail">;
export type QueryAttendanceRecordListDTO = OperationQuery<"/api/app/attendance/records", "get">;
export type RequestAttendanceCorrectionDTO = Schema<"RequestAttendanceCorrection">;
export type RequestAttendanceAbsenceDTO = Schema<"RequestAttendanceAbsence">;
export type AttendanceAnomalyRowDTO = Schema<"AttendanceAnomalyRow">;
export type ResponseAttendanceAnomalyListDTO = Schema<"ResponseAttendanceAnomalyList">;
export type QueryAttendanceAnomalyListDTO = OperationQuery<"/api/app/attendance/anomalies", "get">;
export type ResponseAttendanceEmployeeLookupDTO = Schema<"ResponseAttendanceEmployeeLookup">;
export type QueryAttendanceEmployeeLookupDTO = OperationQuery<"/api/app/attendance/lookups/employees", "get">;
export type AttendanceGeofenceVersionDTO = Schema<"AttendanceGeofenceVersion">;
export type ResponseAttendanceGeofenceListDTO = Schema<"ResponseAttendanceGeofenceList">;
export type ResponseAttendanceGeofenceLocationDTO = Schema<"ResponseAttendanceGeofenceLocation">;
export type QueryAttendanceGeofenceListDTO = OperationQuery<"/api/app/attendance/geofences", "get">;
export type RequestAttendanceGeofenceVersionCreateDTO = Schema<"RequestAttendanceGeofenceVersionCreate">;
export type RequestAttendanceGeofenceVersionCancelDTO = Schema<"RequestAttendanceGeofenceVersionCancel">;
export type AttendanceGeofenceExceptionRowDTO = Schema<"AttendanceGeofenceExceptionRow">;
export type ResponseAttendanceGeofenceExceptionListDTO = Schema<"ResponseAttendanceGeofenceExceptionList">;
export type QueryAttendanceGeofenceExceptionListDTO = OperationQuery<"/api/app/attendance/geofence-exceptions", "get">;
export type RequestAttendanceGeofenceExceptionCreateDTO = Schema<"RequestAttendanceGeofenceExceptionCreate">;
export type RequestAttendanceGeofenceExceptionCancelDTO = Schema<"RequestAttendanceGeofenceExceptionCancel">;
export type QueryAttendanceExportDTO = OperationQuery<"/api/app/attendance/export", "get">;
export type ResponseAttendancePrintDTO = Schema<"ResponseAttendancePrint">;
export type ResponseAttendanceCorrectionReportDTO = Schema<"ResponseAttendanceCorrectionReport">;
export type QueryAttendanceCorrectionReportDTO = OperationQuery<"/api/app/attendance/reports/corrections", "get">;
// ── Import platform (shared schemas, no path) ──
export type ImportIssueSeverityDTO = Schema<"ImportIssueSeverity">;
export type ImportRowIssueDTO = Schema<"ImportRowIssue">;
export type ImportRunStateDTO = Schema<"ImportRunState">;
export type ImportSampleRowDTO = Schema<"ImportSampleRow">;
export type ImportPreviewDTO = Schema<"ImportPreview">;
export type ImportEnqueuedDTO = Schema<"ImportEnqueued">;
export type ImportRunResultDTO = Schema<"ImportRunResult">;
export type ImportRunStatusDTO = Schema<"ImportRunStatus">;
