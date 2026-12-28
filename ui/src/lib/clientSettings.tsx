import type { Overview } from '../api/types';
import type { FactItem } from '../components/Facts';
import { Mono } from '../components/Mono';

// The port rows a mail app needs, worded the same wherever they are shown.
// A listener that is turned off has no port and no row.
export function portFacts(cs: Overview['client_settings']): FactItem[] {
  return [
    ...(cs.submission_port ? [{ label: 'STARTTLS port', value: <Mono>{cs.submission_port}</Mono> }] : []),
    ...(cs.smtps_port ? [{ label: 'TLS port', value: <Mono>{cs.smtps_port}</Mono> }] : []),
  ];
}
