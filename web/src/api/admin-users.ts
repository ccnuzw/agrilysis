import { mapAuthUser, type AuthUser } from "@/api/auth";
import { http, type Envelope } from "@/utils/requests";

/** 管理端用户；在登录用户字段之外多了创建时间。 */
export interface AdminUser extends AuthUser {
  /** 创建时间。 */
  created_at?: string;
}

/** 用户列表分页结果。 */
export interface AdminUserPage {
  /** 当前页用户。 */
  items: AdminUser[];
  /** 总条数。 */
  total: number;
  /** 当前页码。 */
  page: number;
  /** 每页条数。 */
  size: number;
}

/** 用户列表筛选条件。 */
export interface AdminUserQuery {
  /** 页码，从 1 开始。 */
  page: number;
  /** 每页条数。 */
  size: number;
  /** 用户名或昵称模糊搜索。 */
  q: string;
  /** 角色筛选，空表示全部。 */
  role: string;
  /** 状态筛选，空表示全部。 */
  status: string;
}

/** 角色枚举。 */
export const ROLE_SUPER_ADMIN = "super_admin";
/** 角色枚举。 */
export const ROLE_ADMIN = "admin";
/** 角色枚举。 */
export const ROLE_USER = "user";

/**
 * 角色展示名。
 *
 * @param role 后端角色值
 * @returns 中文展示名
 */
export function roleLabel(role: string): string {
  switch (role) {
    case ROLE_SUPER_ADMIN:
      return "超级管理员";
    case ROLE_ADMIN:
      return "管理员";
    default:
      return "用户";
  }
}

/**
 * 把后端用户转成管理端结构。
 *
 * @param raw 后端原始用户
 * @returns 管理端用户
 */
export function mapAdminUser(raw: unknown): AdminUser {
  const base = mapAuthUser({ data: raw });
  const createdAt = (raw as { created_at?: string } | null | undefined)?.created_at;
  return {
    ...base,
    ...(createdAt ? { created_at: createdAt } : {}),
  };
}

/**
 * 分页查询用户。
 *
 * @param query 筛选与分页条件
 * @returns 当前页与总数
 */
export async function listUsers(query: AdminUserQuery): Promise<AdminUserPage> {
  const response = await http.get<
    Envelope<{ items: unknown[]; total: number; page: number; size: number }>
  >("/admin/users", {
    params: {
      page: query.page,
      size: query.size,
      q: query.q || undefined,
      role: query.role || undefined,
      status: query.status || undefined,
    },
  });
  const data = response.data.data;
  return {
    items: (data?.items ?? []).map(mapAdminUser),
    total: data?.total ?? 0,
    page: data?.page ?? query.page,
    size: data?.size ?? query.size,
  };
}

/**
 * 修改用户角色。
 *
 * @param id 用户 ID
 * @param role 目标角色
 * @returns 更新后的用户
 */
export async function updateUserRole(id: number, role: string): Promise<AdminUser> {
  const response = await http.patch<Envelope<unknown>>(`/admin/users/${id}/role`, { role });
  return mapAdminUser(response.data.data);
}

/**
 * 停用或启用用户。
 *
 * @param id 用户 ID
 * @param status 1 启用，0 停用
 * @returns 更新后的用户
 */
export async function updateUserStatus(id: number, status: number): Promise<AdminUser> {
  const response = await http.patch<Envelope<unknown>>(`/admin/users/${id}/status`, { status });
  return mapAdminUser(response.data.data);
}

/**
 * 管理员重置用户密码。
 *
 * @param id 用户 ID
 * @param password 新密码
 */
export async function resetUserPassword(id: number, password: string): Promise<void> {
  await http.post(`/admin/users/${id}/reset-password`, { password });
}
