package api

import "app-professores/internal/store"

const maxStudentsPerList = 200

func listTerms(r *request) (any, error) { return r.q.ListTerms(r.Context()) }

func createTerm(r *request) (any, error) {
	var in store.CreateTermParams
	if err := r.decode(&in); err != nil {
		return nil, err
	}
	term, err := r.q.CreateTerm(r.Context(), in)
	return created{term}, err
}

// archived escolhe entre as turmas ativas e, com ?archived=true, as arquivadas.
func (r *request) archived() bool { return r.URL.Query().Get("archived") == "true" }

func listClasses(r *request) (any, error) { return r.q.ListClasses(r.Context(), r.archived()) }

func createClass(r *request) (any, error) {
	var in store.CreateClassParams
	err := r.decode(&in)
	if err != nil {
		return nil, err
	}
	if in.Name, err = text("name", in.Name); err != nil {
		return nil, err
	}
	class, err := r.q.CreateClass(r.Context(), in)
	return created{class}, err
}

func listStudents(r *request) (any, error) {
	id, err := r.id("id")
	if err != nil {
		return nil, err
	}
	return r.q.ListStudents(r.Context(), id)
}

// addStudents recebe a lista colada e numera a partir do último da chamada.
func addStudents(r *request) (any, error) {
	class, err := r.id("id")
	if err != nil {
		return nil, err
	}
	var in struct {
		Names []string `json:"names"`
	}
	if err := r.decode(&in); err != nil {
		return nil, err
	}
	if len(in.Names) == 0 || len(in.Names) > maxStudentsPerList {
		return nil, invalid("names: de 1 a 200 alunos por lista")
	}
	last, err := r.q.LastRollNumber(r.Context(), class)
	if err != nil {
		return nil, err
	}
	for _, name := range in.Names {
		if name, err = text("names", name); err != nil {
			return nil, err
		}
		student, err := r.q.CreateStudent(r.Context(), name)
		if err != nil {
			return nil, err
		}
		last++
		if err := r.q.Enroll(r.Context(), store.EnrollParams{ClassID: class, StudentID: student, RollNumber: last}); err != nil {
			return nil, err
		}
	}
	students, err := r.q.ListStudents(r.Context(), class)
	return created{students}, err
}

func listCourses(r *request) (any, error) { return r.q.ListCourses(r.Context(), r.archived()) }

// createCourse sem teacher_id atribui a matéria a quem a cria.
func createCourse(r *request) (any, error) {
	var in store.CreateCourseParams
	err := r.decode(&in)
	if err != nil {
		return nil, err
	}
	if in.Subject, err = text("subject", in.Subject); err != nil {
		return nil, err
	}
	if !in.TeacherID.Valid {
		in.TeacherID = r.user
	}
	if err := r.activeTeacher(in.TeacherID); err != nil {
		return nil, err
	}
	course, err := r.q.CreateCourse(r.Context(), in)
	return created{course}, err
}
