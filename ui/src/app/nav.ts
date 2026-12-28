import DocsIcon from '@mui/icons-material/ArticleOutlined';
import HistoryIcon from '@mui/icons-material/HistoryOutlined';
import KeyIcon from '@mui/icons-material/KeyOutlined';
import MailIcon from '@mui/icons-material/MailOutlined';
import MoreIcon from '@mui/icons-material/MoreHorizOutlined';
import OverviewIcon from '@mui/icons-material/SpaceDashboardOutlined';
import AgentIcon from '@mui/icons-material/SmartToyOutlined';
import TokenIcon from '@mui/icons-material/VpnKeyOutlined';
import type { SvgIconComponent } from '@mui/icons-material';

export interface NavItem { to: string; label: string; icon: SvgIconComponent; where: 'both' | 'rail' | 'tabs' }

export const NAV: NavItem[] = [
  { to: '/', label: 'Overview', icon: OverviewIcon, where: 'both' },
  { to: '/logins', label: 'Logins', icon: KeyIcon, where: 'both' },
  { to: '/messages', label: 'Messages', icon: MailIcon, where: 'both' },
  { to: '/audit', label: 'Audit', icon: HistoryIcon, where: 'both' },
  { to: '/tokens', label: 'API tokens', icon: TokenIcon, where: 'rail' },
  { to: '/docs', label: 'API docs', icon: DocsIcon, where: 'rail' },
  { to: '/mcp-docs', label: 'MCP docs', icon: AgentIcon, where: 'rail' },
  { to: '/more', label: 'More', icon: MoreIcon, where: 'tabs' },
];

// "/" is active only on itself; every other item is active on its subtree.
// The More tab also owns the pages that have no tab of their own.
export function isActive(item: NavItem, pathname: string): boolean {
  if (item.to === '/') return pathname === '/';
  if (item.to === '/more' && ['/tokens', '/docs', '/mcp-docs'].some((p) => pathname.startsWith(p))) return true;
  return pathname === item.to || pathname.startsWith(`${item.to}/`);
}
