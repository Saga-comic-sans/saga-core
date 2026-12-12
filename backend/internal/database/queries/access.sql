-- Department of the object a request targets, for role scope checks.

-- name: PatientDepartment :one
SELECT department_id FROM patients WHERE id = $1;

-- name: ResourceDepartment :one
SELECT department_id FROM resources WHERE id = $1;

-- name: FileDepartment :one
SELECT p.department_id FROM files f JOIN patients p ON p.id = f.patient_id WHERE f.id = $1;

-- name: LoanDepartment :one
SELECT r.department_id FROM loans l JOIN resources r ON r.id = l.resource_id WHERE l.id = $1;
