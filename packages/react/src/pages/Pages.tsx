import type { FilagoPageComponent } from '../registry.js';
import { AuthPage } from './AuthPage.js';
import { CustomPage } from './CustomPage.js';
import { DashboardPage } from './DashboardPage.js';
import { ProfilePage } from './ProfilePage.js';
import { ResourceFormPage } from './ResourceFormPage.js';
import { ResourceIndexPage } from './ResourceIndexPage.js';
import { ResourceViewPage } from './ResourceViewPage.js';
import { TenantFormPage } from './TenantFormPage.js';

export { AuthPage, type AuthPageProps } from './AuthPage.js';
export { CustomPage, type CustomPageProps } from './CustomPage.js';
export { DashboardPage, type DashboardPageProps } from './DashboardPage.js';
export { ProfilePage, type ProfilePageProps } from './ProfilePage.js';
export { ResourceFormPage, type ResourceFormPageProps } from './ResourceFormPage.js';
export { ResourceIndexPage, type ResourceIndexPageProps } from './ResourceIndexPage.js';
export { ResourceViewPage, type ResourceViewPageProps } from './ResourceViewPage.js';
export { TenantFormPage, type TenantFormPageProps } from './TenantFormPage.js';
export type { RelationTab } from './RelationSection.js';

/** The page components for the component names that the Go handlers render. */
export const filagoPages: Record<string, FilagoPageComponent> = {
  'Filago/Dashboard': DashboardPage as unknown as FilagoPageComponent,
  'Filago/ResourceIndex': ResourceIndexPage as unknown as FilagoPageComponent,
  'Filago/ResourceForm': ResourceFormPage as unknown as FilagoPageComponent,
  'Filago/ResourceView': ResourceViewPage as unknown as FilagoPageComponent,
  'Filago/Auth': AuthPage as unknown as FilagoPageComponent,
  'Filago/Profile': ProfilePage as unknown as FilagoPageComponent,
  'Filago/TenantForm': TenantFormPage as unknown as FilagoPageComponent,
  'Filago/CustomPage': CustomPage as unknown as FilagoPageComponent,
};
