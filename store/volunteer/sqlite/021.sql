-- Backfill only untouched imported tasks, using original labels without shift times.
WITH RECURSIVE labels AS (
  SELECT t.id AS task_id, e.id AS seq, trim(substr(i.project, length(t.title) + 1), ' -') AS label
  FROM school_task t
  JOIN school_enrollment e ON e.task_id = t.id
  JOIN school_import_record i ON i.enrollment_id = e.id
  WHERE t.description = '历史工时导入' AND e.position_id IS NOT NULL
    AND substr(i.project, 1, length(t.title)) = t.title
), parts(task_id, seq, idx, duty, rest) AS (
  SELECT task_id, seq, 0, '', replace(replace(replace(replace(replace(label, '及', '、'), '，', '、'), ',', '、'), '；', '、'), ';', '、') || '、'
  FROM labels
  UNION ALL
  SELECT task_id, seq, idx + 1, trim(substr(rest, 1, instr(rest, '、') - 1)), substr(rest, instr(rest, '、') + 1)
  FROM parts WHERE rest <> ''
), ranked AS (
  SELECT *, row_number() OVER (PARTITION BY task_id, duty ORDER BY seq, idx) AS occurrence
  FROM parts WHERE duty <> ''
), descriptions AS (
  SELECT task_id, group_concat(duty, '、' ORDER BY seq, idx) AS description
  FROM ranked WHERE occurrence = 1 GROUP BY task_id
)
UPDATE school_task SET description = descriptions.description
FROM descriptions WHERE school_task.id = descriptions.task_id;
