import type { JobProgressEvent, Notification, NotificationAction } from '@filago/core';
import type { Translate } from '../i18n.js';

/** The start of the notification id for all progress of one import or export. */
export function jobNotificationPrefix({ job_id }: JobProgressEvent): string {
  return `fg_job_${job_id}_`;
}

/** The notification for the progress or the result of an import or export in the queue. */
export function jobNotification(t: Translate, job: JobProgressEvent): Notification {
  const { status, label, processed_rows: count, total_rows: total, failed_rows: failed } = job;
  const isFinished = status === 'completed' || status === 'failed';

  const lines: string[] = [];
  if (!isFinished && total > 0) {
    lines.push(t('job_rows_of', 'Rows: :count of :total', { count, total }));
  } else if (count > 0) {
    lines.push(t('job_rows', 'Rows: :count', { count }));
  }
  if (failed > 0) lines.push(t('job_failed_rows', 'Rows with errors: :count', { count: failed }));

  const actions: NotificationAction[] = [];
  if (job.download_url) {
    actions.push({
      name: 'download',
      label: t('download', 'Download'),
      color: 'primary',
      url: job.download_url,
      external: true,
    });
  }
  if (job.failed_rows_url) {
    actions.push({
      name: 'failed_rows',
      label: t('download_failed_rows', 'Download the rows with errors'),
      url: job.failed_rows_url,
      external: true,
    });
  }

  const outcome = {
    queued: { status: 'info', title: t('job_queued', ':label is waiting to start', { label }) },
    running: { status: 'info', title: t('job_running', ':label is in progress', { label }) },
    completed: {
      status: failed > 0 ? 'warning' : 'success',
      title: t('job_completed', ':label is complete', { label }),
    },
    failed: { status: 'danger', title: t('job_failed', ':label failed', { label }) },
  } as const;
  return {
    ...outcome[status],
    // The result shows again after the user closes the progress.
    id: `${jobNotificationPrefix(job)}${isFinished ? 'result' : 'progress'}`,
    body: lines.join('\n') || undefined,
    persistent: !isFinished || status === 'failed' || actions.length > 0,
    actions,
  };
}
