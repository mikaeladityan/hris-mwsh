import { unwrapBff } from "@/lib/bff-result";
import { toExpiringContractQuery, type QueryExpiringContractDTO } from "@hris/shared/organization/expiring-query.schema";
import type {
    OperationQuery,
    RequestAssignmentCancelDTO,
    RequestAssignmentCreateDTO,
    RequestContractCancelDTO,
    RequestContractCreateDTO,
    RequestContractTypeCreateDTO,
    RequestContractTypeUpdateDTO,
    ResponseAssignmentDTO,
    ResponseAssignmentListDTO,
    ResponseContractDTO,
    ResponseContractListDTO,
    ResponseContractTypeDTO,
    ResponseContractTypeListDTO,
    ResponseExpiringContractListDTO,
    ResponseOrganizationLookupListDTO,
} from "@/lib/contract-types";
import {
    organizationCancelAssignmentFn,
    organizationCancelContractFn,
    organizationCreateAssignmentFn,
    organizationCreateContractFn,
    organizationCreateContractTypeFn,
    organizationDeleteContractTypeFn,
    organizationListAssignmentsFn,
    organizationListContractsFn,
    organizationListExpiringContractsFn,
    organizationLookupContractTypesFn,
    organizationLookupDivisionsFn,
    organizationLookupPositionsFn,
    organizationUpdateContractTypeFn,
} from "./organization.functions";

/** The query of the lookups: `search`, `page`, `take` (the three lookups share the shape). */
type OrganizationLookupQuery = OperationQuery<"/api/app/organization/lookups/divisions", "get">;

const lookupQuery = (params: OrganizationLookupQuery): OrganizationLookupQuery => ({
    search: params.search,
    page: params.page,
    take: params.take,
});

// ── Reads of one employee: full lists, no paging ──
/** Without `asOf` the list is the full history, including closed and cancelled rows (O-AC44). */
export const assignments = async (employeeId: string, asOf?: string): Promise<ResponseAssignmentListDTO> =>
    unwrapBff(await organizationListAssignmentsFn({ data: { params: { id: employeeId }, query: { as_of: asOf } } }));

export const contracts = async (employeeId: string): Promise<ResponseContractListDTO> =>
    unwrapBff(await organizationListContractsFn({ data: { params: { id: employeeId } } }));

// ── Worklist: paged, page size 25 ──
export const expiring = async (params: QueryExpiringContractDTO = {}): Promise<ResponseExpiringContractListDTO> =>
    unwrapBff(await organizationListExpiringContractsFn({ data: { query: toExpiringContractQuery(params) } }));

// ── Lookups (no permission key) ──
export const divisions = async (params: OrganizationLookupQuery = {}): Promise<ResponseOrganizationLookupListDTO> =>
    unwrapBff(await organizationLookupDivisionsFn({ data: { query: lookupQuery(params) } }));

export const positions = async (params: OrganizationLookupQuery = {}): Promise<ResponseOrganizationLookupListDTO> =>
    unwrapBff(await organizationLookupPositionsFn({ data: { query: lookupQuery(params) } }));

export const contractTypes = async (params: OrganizationLookupQuery = {}): Promise<ResponseContractTypeListDTO> =>
    unwrapBff(await organizationLookupContractTypesFn({ data: { query: lookupQuery(params) } }));

// ── Writes ──
export const createAssignment = async (employeeId: string, body: RequestAssignmentCreateDTO): Promise<ResponseAssignmentDTO> =>
    unwrapBff(await organizationCreateAssignmentFn({ data: { params: { id: employeeId }, body } }));

export const cancelAssignment = async (id: string, body: RequestAssignmentCancelDTO): Promise<ResponseAssignmentDTO> =>
    unwrapBff(await organizationCancelAssignmentFn({ data: { params: { id }, body } }));

export const createContract = async (employeeId: string, body: RequestContractCreateDTO): Promise<ResponseContractDTO> =>
    unwrapBff(await organizationCreateContractFn({ data: { params: { id: employeeId }, body } }));

export const cancelContract = async (id: string, body: RequestContractCancelDTO): Promise<ResponseContractDTO> =>
    unwrapBff(await organizationCancelContractFn({ data: { params: { id }, body } }));

export const createContractType = async (body: RequestContractTypeCreateDTO): Promise<ResponseContractTypeDTO> =>
    unwrapBff(await organizationCreateContractTypeFn({ data: { body } }));

export const updateContractType = async (id: string, body: RequestContractTypeUpdateDTO): Promise<ResponseContractTypeDTO> =>
    unwrapBff(await organizationUpdateContractTypeFn({ data: { params: { id }, body } }));

export const deleteContractType = async (id: string): Promise<void> => {
    unwrapBff(await organizationDeleteContractTypeFn({ data: { params: { id } } }));
};
