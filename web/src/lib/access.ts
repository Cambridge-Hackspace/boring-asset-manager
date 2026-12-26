// Holders of roles, as the access page shows them (#436, docs/access.md#the-access-page).

import type { RoleAssignment } from './models';

/** Someone or something that holds roles: a user, an API token or a kiosk, or an incoming hook. */
export interface Holder {
  kind: 'user' | 'token' | 'hook';
  id: string;
  name: string;
  roles: RoleAssignment[];
  /** Whether the access page may change its roles. */
  editable: boolean;
  /** Where its roles are changed when not on the access page. */
  href?: string;
}
